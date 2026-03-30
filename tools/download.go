package tools

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/galimru/apkdl-mcp/client"
	"github.com/galimru/apkdl-mcp/internal/config"
	"github.com/galimru/apkdl-mcp/internal/proto"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// RegisterDownloadTools registers download_apk and list_splits with the MCP server.
func RegisterDownloadTools(s *server.MCPServer, c client.APIClient, cfg *config.Config) {
	s.AddTool(
		mcp.NewTool("list_splits",
			mcp.WithDescription("List available split APK names for an Android app."),
			mcp.WithString("package",
				mcp.Required(),
				mcp.Description("Android package name, e.g. \"com.whatsapp\""),
			),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return listSplits(ctx, c, req)
		},
	)

	s.AddTool(
		mcp.NewTool("download_apk",
			mcp.WithDescription("Download APK files for an Android app from Google Play. Downloads the base APK and optionally splits and OBB files."),
			mcp.WithString("package",
				mcp.Required(),
				mcp.Description("Android package name, e.g. \"com.whatsapp\""),
			),
			mcp.WithString("output_dir",
				mcp.Description("Directory to save downloaded files (default from config)"),
			),
			mcp.WithNumber("version_code",
				mcp.Description("Specific version code to download (default: latest)"),
			),
			mcp.WithBoolean("no_splits",
				mcp.Description("Skip split APKs (default: false)"),
			),
			mcp.WithBoolean("no_extras",
				mcp.Description("Skip OBB and asset pack files (default: false)"),
			),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return downloadAPK(ctx, c, cfg, req)
		},
	)
}

type downloadedFile struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
}

type downloadResult struct {
	Files []downloadedFile `json:"files"`
}

func listSplits(ctx context.Context, c client.APIClient, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	pkg, err := req.RequireString("package")
	if err != nil {
		return nil, err
	}

	raw, err := c.Details(ctx, pkg)
	if err != nil {
		if client.IsNotFound(err) {
			return mcp.NewToolResultText(fmt.Sprintf("App %q not found.", pkg)), nil
		}
		return nil, fmt.Errorf("get details for %s: %w", pkg, err)
	}

	splits := proto.ParseSplits(raw)
	if len(splits) == 0 {
		return mcp.NewToolResultText("No splits found for this app."), nil
	}
	return structJSON(splits)
}

func downloadAPK(ctx context.Context, c client.APIClient, cfg *config.Config, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	pkg, err := req.RequireString("package")
	if err != nil {
		return nil, err
	}

	outputDir := cfg.OutputDir
	if s := req.GetString("output_dir", ""); s != "" {
		outputDir = s
	}

	var versionCode int64
	if v := req.GetFloat("version_code", 0); v > 0 {
		versionCode = int64(v)
	}

	noSplits := req.GetBool("no_splits", false)
	noExtras := req.GetBool("no_extras", false)

	// Resolve version code from details if not provided.
	if versionCode == 0 {
		detailsRaw, err := c.Details(ctx, pkg)
		if err != nil {
			if client.IsNotFound(err) {
				return mcp.NewToolResultText(fmt.Sprintf("App %q not found.", pkg)), nil
			}
			return nil, fmt.Errorf("get details for %s: %w", pkg, err)
		}
		details := proto.ParseDetails(detailsRaw)
		if details == nil {
			return mcp.NewToolResultText(fmt.Sprintf("App %q not found or unavailable.", pkg)), nil
		}
		versionCode = details.VersionCode
	}

	if err := c.Purchase(ctx, pkg, versionCode); err != nil {
		return nil, fmt.Errorf("purchase %s: %w", pkg, err)
	}

	deliveryRaw, err := c.Delivery(ctx, pkg, versionCode)
	if err != nil {
		return nil, fmt.Errorf("delivery for %s: %w", pkg, err)
	}

	delivery := proto.ParseDelivery(deliveryRaw)
	if delivery == nil || delivery.DownloadURL == "" {
		return mcp.NewToolResultText(
			"No download URL returned. The app may require purchase or is unavailable for this device.",
		), nil
	}

	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return nil, fmt.Errorf("create output dir %s: %w", outputDir, err)
	}

	var files []downloadedFile

	// Download base APK.
	baseName := fmt.Sprintf("%s-%d.apk", pkg, versionCode)
	basePath := filepath.Join(outputDir, baseName)
	cookies := cookieMap(delivery.Cookies)
	n, err := downloadFile(ctx, basePath, delivery.DownloadURL, cookies)
	if err != nil {
		return nil, fmt.Errorf("download base APK: %w", err)
	}
	files = append(files, downloadedFile{Name: baseName, Path: basePath, SizeBytes: n})

	// Download split APKs.
	if !noSplits {
		for _, split := range delivery.Splits {
			name := fmt.Sprintf("%s-%d-%s.apk", pkg, versionCode, split.Name)
			path := filepath.Join(outputDir, name)
			n, err := downloadFile(ctx, path, split.URL, cookies)
			if err != nil {
				return nil, fmt.Errorf("download split %s: %w", split.Name, err)
			}
			files = append(files, downloadedFile{Name: name, Path: path, SizeBytes: n})
		}
	}

	// Download OBB / asset packs.
	if !noExtras {
		for _, af := range delivery.AdditionalFiles {
			vc := af.VersionCode
			if vc == 0 {
				vc = versionCode
			}
			name := fmt.Sprintf("%s.%d.%s%s", af.TypeLabel(), vc, pkg, af.Extension())
			path := filepath.Join(outputDir, name)
			n, err := downloadFile(ctx, path, af.URL, cookies)
			if err != nil {
				return nil, fmt.Errorf("download %s: %w", name, err)
			}
			files = append(files, downloadedFile{Name: name, Path: path, SizeBytes: n})
		}
	}

	return structJSON(downloadResult{Files: files})
}

// cookieMap converts the cookie list from DeliveryResult into a header string.
func cookieMap(cookies []map[string]string) string {
	var parts []string
	for _, c := range cookies {
		name := c["name"]
		value := c["value"]
		if name != "" {
			parts = append(parts, name+"="+value)
		}
	}
	return strings.Join(parts, "; ")
}

// downloadFile streams url to dst and returns the number of bytes written.
func downloadFile(ctx context.Context, dst, url, cookies string) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	if cookies != "" {
		req.Header.Set("Cookie", cookies)
	}

	httpClient := &http.Client{Timeout: 10 * time.Minute}
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("download %s returned %d", url, resp.StatusCode)
	}

	f, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	n, err := io.Copy(f, resp.Body)
	if err != nil {
		return n, fmt.Errorf("write %s: %w", dst, err)
	}
	return n, nil
}
