package profiles

import (
	"bufio"
	"embed"
	"math/rand"
	"strings"
)

//go:embed *.properties
var profileFiles embed.FS

// Profile is a device profile used to obtain anonymous auth tokens.
// Keys and values come directly from the .properties file.
type Profile struct {
	Name string
	Data map[string]string
}

// priorityArm64 lists profile names ordered by reliability with Aurora Store.
var priorityArm64 = []string{"Pv", "D2", "eV", "iq", "Fj", "HE", "VP", "Hb", "p6", "B1"}

// priorityArmv7 lists profile names ordered by reliability with Aurora Store.
var priorityArmv7 = []string{"XK", "Gj", "IV", "Gb"}

// Load returns profiles matching arch ("arm64" or "armv7"), ordered by priority.
// Remaining profiles are appended in random order after the priority list.
func Load(arch string) []Profile {
	all := loadAll()

	var priority []string
	if arch == "armv7" {
		priority = priorityArmv7
	} else {
		priority = priorityArm64
	}

	var pool []Profile
	for _, p := range all {
		pf := p.Data["Platforms"]
		switch arch {
		case "armv7":
			if !strings.Contains(pf, "armeabi-v7a") || strings.Contains(pf, "arm64-v8a") {
				continue
			}
		default: // arm64
			if !strings.Contains(pf, "arm64-v8a") {
				continue
			}
		}
		pool = append(pool, p)
	}

	seen := make(map[string]bool)
	var result []Profile

	for _, key := range priority {
		for _, p := range pool {
			if p.Name == key && !seen[key] {
				result = append(result, p)
				seen[key] = true
				break
			}
		}
	}

	rest := make([]Profile, 0, len(pool))
	for _, p := range pool {
		if !seen[p.Name] {
			rest = append(rest, p)
		}
	}
	rand.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
	result = append(result, rest...)
	return result
}

func loadAll() []Profile {
	entries, err := profileFiles.ReadDir(".")
	if err != nil {
		return nil
	}

	var profiles []Profile
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".properties") {
			continue
		}
		data, err := profileFiles.ReadFile(e.Name())
		if err != nil {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".properties")
		props := parseProperties(data)
		profiles = append(profiles, Profile{Name: name, Data: props})
	}
	return profiles
}

func parseProperties(data []byte) map[string]string {
	m := make(map[string]string)
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx < 0 {
			continue
		}
		key := line[:idx]
		val := line[idx+1:]
		m[key] = val
	}
	return m
}
