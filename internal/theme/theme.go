package theme

import (
	"bufio"
	"os"
	"strings"
)

// Theme maps color names from themes.env (without the leading '$') to hex
// codes.
type Theme map[string]string

// Color resolves "$red" -> "#a60000".
//   - If spec starts with "$", look up the name in the theme map (returns "" if
//     missing).
//   - Otherwise, return spec as-is so literal hex codes like "#a60000" still
//     work.
func (t Theme) Color(spec string) string {
	if spec == "" {
		return ""
	}
	if strings.HasPrefix(spec, "$") {
		if val, ok := t[spec[1:]]; ok {
			return val
		}
		return ""
	}
	return spec
}

// Load parses a simple key=value file like themes.env.  If path is empty or
// the file does not exist, it returns an empty Theme and nil error.
// so theming stays strictly optional.
func Load(path string) (Theme, error) {
	t := make(Theme)
	if path == "" {
		return t, nil
	}

	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return t, nil
		}
		return nil, err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)

		// Strip surrounding quotes if present (e.g., red="#a60000").
		v = strings.Trim(v, `"'`)

		if k != "" && v != "" {
			t[k] = v
		}
	}
	return t, sc.Err()
}
