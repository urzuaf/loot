package lut

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"loot/internal/color"
)

// ParseDotCube parses a standard Adobe .cube 3D LUT from r (B -> G -> R order).
func ParseDotCube(r io.Reader) (*Cube, error) {
	c, _, err := ParseDotCubeWithTitle(r)
	return c, err
}

// ParseDotCubeWithTitle parses a standard Adobe .cube 3D LUT from r and returns
// both the cube and its optional TITLE header (with surrounding quotes stripped).
func ParseDotCubeWithTitle(r io.Reader) (*Cube, string, error) {
	scanner := bufio.NewScanner(r)
	var (
		cube  *Cube
		title string
		size  int
		count int
		total int
	)

	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if strings.HasPrefix(line, "TITLE") {
			rest := strings.TrimSpace(strings.TrimPrefix(line, "TITLE"))
			if len(rest) >= 2 && ((rest[0] == '"' && rest[len(rest)-1] == '"') || (rest[0] == '\'' && rest[len(rest)-1] == '\'')) {
				rest = rest[1 : len(rest)-1]
			}
			title = strings.TrimSpace(rest)
			continue
		}

		if strings.HasPrefix(line, "DOMAIN_MIN") ||
			strings.HasPrefix(line, "DOMAIN_MAX") {
			continue
		}

		if strings.HasPrefix(line, "LUT_3D_SIZE") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				return nil, "", fmt.Errorf("line %d: missing LUT_3D_SIZE value", lineNum)
			}
			n, err := strconv.Atoi(fields[1])
			if err != nil || n < 2 {
				return nil, "", fmt.Errorf("line %d: invalid LUT_3D_SIZE %q", lineNum, fields[1])
			}
			size = n
			total = size * size * size
			cube = CreateCube(size)
			continue
		}

		if cube == nil {
			return nil, "", fmt.Errorf("line %d: LUT data found before LUT_3D_SIZE", lineNum)
		}

		fields := strings.Fields(line)
		if len(fields) != 3 {
			return nil, "", fmt.Errorf("line %d: expected 3 RGB values, got %d", lineNum, len(fields))
		}

		rv, err := strconv.ParseFloat(fields[0], 32)
		if err != nil {
			return nil, "", fmt.Errorf("line %d: invalid R value %q: %w", lineNum, fields[0], err)
		}
		gv, err := strconv.ParseFloat(fields[1], 32)
		if err != nil {
			return nil, "", fmt.Errorf("line %d: invalid G value %q: %w", lineNum, fields[1], err)
		}
		bv, err := strconv.ParseFloat(fields[2], 32)
		if err != nil {
			return nil, "", fmt.Errorf("line %d: invalid B value %q: %w", lineNum, fields[2], err)
		}

		if count >= total {
			return nil, "", fmt.Errorf("line %d: too many LUT entries (expected %d)", lineNum, total)
		}

		ri := count % size
		gi := (count / size) % size
		bi := count / (size * size)
		cube.Positions[bi][gi][ri] = color.RGB{
			R: float32(rv),
			G: float32(gv),
			B: float32(bv),
		}
		count++
	}
	if err := scanner.Err(); err != nil {
		return nil, "", fmt.Errorf("reading .cube: %w", err)
	}

	if cube == nil {
		return nil, "", fmt.Errorf("missing LUT_3D_SIZE header")
	}
	if count != total {
		return nil, "", fmt.Errorf("incomplete .cube data: got %d entries, want %d", count, total)
	}
	return cube, title, nil
}

// LoadDotCube reads and parses a .cube 3D LUT file from disk.
func LoadDotCube(path string) (*Cube, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening .cube file %s: %w", path, err)
	}
	defer f.Close()

	c, err := ParseDotCube(f)
	if err != nil {
		return nil, fmt.Errorf("parsing .cube file %s: %w", path, err)
	}
	return c, nil
}
