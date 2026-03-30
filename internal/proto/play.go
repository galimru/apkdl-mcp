package proto

import (
	"fmt"
	"math"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
)

// field holds a single decoded protobuf field.
type field struct {
	num  protowire.Number
	typ  protowire.Type
	data []byte // set for BytesType
	val  uint64 // set for VarintType, Fixed32Type, Fixed64Type
}

// decode decodes all top-level fields in b, skipping malformed entries.
func decode(b []byte) []field {
	var fields []field
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			break
		}
		b = b[n:]

		switch typ {
		case protowire.VarintType:
			v, n := protowire.ConsumeVarint(b)
			if n < 0 {
				return fields
			}
			fields = append(fields, field{num: num, typ: typ, val: v})
			b = b[n:]
		case protowire.BytesType:
			v, n := protowire.ConsumeBytes(b)
			if n < 0 {
				return fields
			}
			cp := make([]byte, len(v))
			copy(cp, v)
			fields = append(fields, field{num: num, typ: typ, data: cp})
			b = b[n:]
		case protowire.Fixed32Type:
			v, n := protowire.ConsumeFixed32(b)
			if n < 0 {
				return fields
			}
			fields = append(fields, field{num: num, typ: typ, val: uint64(v)})
			b = b[n:]
		case protowire.Fixed64Type:
			v, n := protowire.ConsumeFixed64(b)
			if n < 0 {
				return fields
			}
			fields = append(fields, field{num: num, typ: typ, val: v})
			b = b[n:]
		default:
			n := protowire.ConsumeFieldValue(num, typ, b)
			if n < 0 {
				return fields
			}
			b = b[n:]
		}
	}
	return fields
}

func getBytes(fields []field, num protowire.Number) []byte {
	for _, f := range fields {
		if f.num == num && f.typ == protowire.BytesType {
			return f.data
		}
	}
	return nil
}

func getString(fields []field, num protowire.Number) string {
	b := getBytes(fields, num)
	if b == nil {
		return ""
	}
	return string(b)
}

func getInt(fields []field, num protowire.Number) (int64, bool) {
	for _, f := range fields {
		if f.num == num && f.typ == protowire.VarintType {
			return int64(f.val), true
		}
	}
	return 0, false
}

func getFloat32(fields []field, num protowire.Number) (float32, bool) {
	for _, f := range fields {
		if f.num == num && f.typ == protowire.Fixed32Type {
			return math.Float32frombits(uint32(f.val)), true
		}
	}
	return 0, false
}

func getAllBytes(fields []field, num protowire.Number) [][]byte {
	var out [][]byte
	for _, f := range fields {
		if f.num == num && f.typ == protowire.BytesType {
			out = append(out, f.data)
		}
	}
	return out
}

// navigate walks a nested protobuf path and returns decoded fields at the leaf.
func navigate(b []byte, path ...int) []field {
	data := b
	for _, num := range path {
		fields := decode(data)
		sub := getBytes(fields, protowire.Number(num))
		if sub == nil {
			return nil
		}
		data = sub
	}
	return decode(data)
}

// AppSummary is a search result entry.
type AppSummary struct {
	Package   string `json:"package"`
	Title     string `json:"title"`
	Developer string `json:"developer"`
}

// AppDetails holds structured app metadata.
type AppDetails struct {
	Package       string `json:"package"`
	Title         string `json:"title"`
	Developer     string `json:"developer"`
	VersionString string `json:"version_string"`
	VersionCode   int64  `json:"version_code"`
	Rating        string `json:"rating,omitempty"`
	Downloads     string `json:"downloads,omitempty"`
	PlayURL       string `json:"play_url"`
}

// SplitInfo holds metadata for a split APK.
type SplitInfo struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Size int64  `json:"size"`
}

// AdditionalFile holds metadata for an OBB or asset pack.
type AdditionalFile struct {
	FileType    int    `json:"file_type"` // 0=main OBB, 1=patch OBB, 2=asset pack
	VersionCode int64  `json:"version_code"`
	Size        int64  `json:"size"`
	URL         string `json:"url"`
	Gzipped     bool   `json:"gzipped"`
}

// TypeLabel returns "main", "patch", or "asset".
func (a AdditionalFile) TypeLabel() string {
	switch a.FileType {
	case 1:
		return "patch"
	case 2:
		return "asset"
	default:
		return "main"
	}
}

// Extension returns ".obb" or ".apk".
func (a AdditionalFile) Extension() string {
	if a.FileType == 2 {
		return ".apk"
	}
	return ".obb"
}

// DeliveryResult holds download URLs from the delivery API.
type DeliveryResult struct {
	DownloadURL     string              `json:"download_url"`
	DownloadSize    int64               `json:"download_size"`
	SHA1            string              `json:"sha1"`
	Cookies         []map[string]string `json:"cookies,omitempty"`
	Splits          []SplitInfo         `json:"splits,omitempty"`
	AdditionalFiles []AdditionalFile    `json:"additional_files,omitempty"`
}

// ParseSearch recursively finds DocV2 entries in raw and returns up to limit results.
func ParseSearch(raw []byte, limit int) []AppSummary {
	docs := findDocV2(raw, 0)
	seen := make(map[string]bool)
	var results []AppSummary
	for _, d := range docs {
		if !seen[d.Package] && len(results) < limit {
			seen[d.Package] = true
			results = append(results, d)
		}
	}
	return results
}

func findDocV2(data []byte, depth int) []AppSummary {
	if depth > 10 {
		return nil
	}
	fields := decode(data)

	f1 := getString(fields, 1)
	f5 := getString(fields, 5)
	if f1 != "" && strings.Contains(f1, ".") && !strings.Contains(f1, " ") && f5 != "" {
		return []AppSummary{{Package: f1, Title: f5, Developer: getString(fields, 6)}}
	}

	var results []AppSummary
	for _, f := range fields {
		if f.typ == protowire.BytesType && len(f.data) > 20 {
			results = append(results, findDocV2(f.data, depth+1)...)
		}
	}
	return results
}

// ParseDetails parses a details protobuf response.
// Path: ResponseWrapper[1] → Payload[2] → DetailsResponse[4] → DocV2
func ParseDetails(raw []byte) *AppDetails {
	docFields := navigate(raw, 1, 2, 4)
	if docFields == nil {
		return nil
	}

	pkg := getString(docFields, 1)
	if pkg == "" {
		return nil
	}

	d := &AppDetails{
		Package:   pkg,
		Title:     getString(docFields, 5),
		Developer: getString(docFields, 6),
		PlayURL:   "https://play.google.com/store/apps/details?id=" + pkg,
	}

	// AggregateRating at field 14: sub 17 = display string, sub 2 = float32 rating
	if ratingB := getBytes(docFields, 14); ratingB != nil {
		rf := decode(ratingB)
		d.Rating = getString(rf, 17)
		if d.Rating == "" {
			if star, ok := getFloat32(rf, 2); ok && star > 0 {
				d.Rating = fmt.Sprintf("%.1f", star)
			}
		}
	}

	// DocDetails[13] → AppDetails[1]
	if ddB := getBytes(docFields, 13); ddB != nil {
		dd := decode(ddB)
		if adB := getBytes(dd, 1); adB != nil {
			ad := decode(adB)
			if vc, ok := getInt(ad, 3); ok {
				d.VersionCode = vc
			}
			d.VersionString = getString(ad, 4)
			d.Downloads = getString(ad, 61)
		}
	}

	return d
}

// ParseSplits extracts split names from a details response.
func ParseSplits(raw []byte) []string {
	docFields := navigate(raw, 1, 2, 4)
	if docFields == nil {
		return nil
	}

	ddB := getBytes(docFields, 13)
	if ddB == nil {
		return nil
	}
	dd := decode(ddB)

	adB := getBytes(dd, 1)
	if adB == nil {
		return nil
	}
	ad := decode(adB)

	seen := make(map[string]bool)
	var splits []string

	// File entries at field 17; each has splitId at field 9
	for _, fileB := range getAllBytes(ad, 17) {
		ff := decode(fileB)
		sid := getString(ff, 9)
		if sid != "" && !seen[sid] {
			seen[sid] = true
			splits = append(splits, sid)
		}
	}

	return splits
}

// ParseDelivery parses a delivery protobuf response.
// Tries payload field numbers 21, 5, 4, 6 in order (matching different API versions).
func ParseDelivery(raw []byte) *DeliveryResult {
	for _, payloadFN := range []int{21, 5, 4, 6} {
		addFields := navigate(raw, 1, payloadFN, 2)
		if addFields != nil && getString(addFields, 3) != "" {
			return extractDelivery(addFields)
		}
	}
	return extractDeliveryFallback(raw)
}

func extractDelivery(fields []field) *DeliveryResult {
	appVC, _ := getInt(fields, 29)

	result := &DeliveryResult{
		DownloadURL: getString(fields, 3),
		SHA1:        getString(fields, 5),
	}
	if sz, ok := getInt(fields, 1); ok {
		result.DownloadSize = sz
	}

	// Field 4 (repeated): cookies OR OBB metadata.
	// Cookies have f1=string(name), f2=string(value).
	// OBBs have f1=varint(fileType), f2=varint(vc), f3=varint(size), f4=string(url).
	for _, f4B := range getAllBytes(fields, 4) {
		cf := decode(f4B)
		isString := false
		for _, f := range cf {
			if f.num == 1 {
				isString = f.typ == protowire.BytesType
				break
			}
		}
		if isString {
			name := getString(cf, 1)
			value := getString(cf, 2)
			if name != "" {
				result.Cookies = append(result.Cookies, map[string]string{"name": name, "value": value})
			}
		} else {
			url := getString(cf, 4)
			if strings.HasPrefix(url, "https://") {
				ft, _ := getInt(cf, 1)
				vc, ok := getInt(cf, 2)
				if !ok {
					vc = appVC
				}
				sz, _ := getInt(cf, 3)
				result.AdditionalFiles = append(result.AdditionalFiles, AdditionalFile{
					FileType:    int(ft),
					VersionCode: vc,
					Size:        sz,
					URL:         url,
				})
			}
		}
	}

	// Splits at field 15 (repeated): 1=name, 2=size, 5=downloadUrl
	for _, splitB := range getAllBytes(fields, 15) {
		sf := decode(splitB)
		url := getString(sf, 5)
		if url == "" {
			continue
		}
		name := getString(sf, 1)
		if name == "" {
			name = fmt.Sprintf("split%d", len(result.Splits))
		}
		sz, _ := getInt(sf, 2)
		result.Splits = append(result.Splits, SplitInfo{Name: name, URL: url, Size: sz})
	}

	// Asset packs at field 18 (repeated): 1=fileType, 2=size, 3=downloadUrl
	for _, afB := range getAllBytes(fields, 18) {
		af := decode(afB)
		url := getString(af, 3)
		if !strings.HasPrefix(url, "https://") {
			continue
		}
		ft, _ := getInt(af, 1)
		sz, _ := getInt(af, 2)
		result.AdditionalFiles = append(result.AdditionalFiles, AdditionalFile{
			FileType: int(ft),
			Size:     sz,
			URL:      url,
			Gzipped:  ft == 2,
		})
	}

	return result
}

func extractDeliveryFallback(raw []byte) *DeliveryResult {
	urls := extractHTTPSURLs(raw)
	result := &DeliveryResult{}
	if len(urls) > 0 {
		result.DownloadURL = urls[0]
	}
	return result
}

func extractHTTPSURLs(data []byte) []string {
	fields := decode(data)
	var urls []string
	for _, f := range fields {
		if f.typ != protowire.BytesType {
			continue
		}
		s := string(f.data)
		if strings.HasPrefix(s, "https://") &&
			(strings.Contains(s, "android.clients.google.com") || strings.Contains(s, "play")) {
			urls = append(urls, s)
		}
		urls = append(urls, extractHTTPSURLs(f.data)...)
	}
	return urls
}
