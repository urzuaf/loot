package lut

import (
	"fmt"
	"strconv"
	"strings"

	"loot/internal/color"
)

type Cube struct {
	Positions [][][]color.RGB
}

func CreateCube(size int) *Cube {
	if size <= 1 {
		size = 2
	}

	positions := make([][][]color.RGB, size)
	for b := range size {
		positions[b] = make([][]color.RGB, size)
		for g := range size {
			positions[b][g] = make([]color.RGB, size)
		}
	}

	return &Cube{Positions: positions}
}

func Generate(size int, transform func(color.RGB) color.RGB) *Cube {
	cube := CreateCube(size)
	size = cube.GetSize()
	maxIndex := float32(size - 1)

	for b := range size {
		for g := range size {
			for r := range size {
				in := color.RGB{
					R: float32(r) / maxIndex,
					G: float32(g) / maxIndex,
					B: float32(b) / maxIndex,
				}
				cube.Positions[b][g][r] = transform(in)
			}
		}
	}

	return cube
}

func NewIdentity(size int) *Cube {
	return Generate(size, func(c color.RGB) color.RGB {
		return c
	})
}

func (c *Cube) GetSize() int {
	return len(c.Positions)
}

func ToDotCube(c *Cube, title string) string {
	var cube strings.Builder
	size := c.GetSize()

	cubeTitle := "TITLE " + "\"" + title + "\"" + "\n"
	cubeSize := "LUT_3D_SIZE " + strconv.Itoa(size) + "\n"

	cube.WriteString(cubeTitle)
	cube.WriteString(cubeSize)

	for b := range len(c.Positions) {
		for g := range len(c.Positions) {
			for r := range len(c.Positions) {
				pos := c.Positions[b][g][r]
				cube.WriteString(fmt.Sprintf("%.6f %.6f %.6f\n", pos.R, pos.G, pos.B))
			}
		}
	}

	return cube.String()
}
