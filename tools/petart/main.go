// SPDX-License-Identifier: AGPL-3.0-only
// petart slices the two approved transparent design sheets for the desktop renderer.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
)

type sheet struct {
	file  string
	edges []int
	names []string
}

func main() {
	if len(os.Args) != 4 {
		panic("usage: petart <trio.png> <quartet.png> <assets-dir>")
	}
	for _, s := range []sheet{
		{os.Args[1], []int{0, 512, 1024, 1536}, []string{"deepwater", "frost", "ember"}},
		{os.Args[2], []int{0, 384, 768, 1139, 1536}, []string{"orbit", "moon", "lattice", "rosette"}},
	} {
		f, err := os.Open(s.file)
		must(err)
		im, err := png.Decode(f)
		f.Close()
		must(err)
		if im.Bounds().Dx() != 1536 || im.Bounds().Dy() != 1024 {
			panic("unexpected dimensions")
		}
		for row, bounds := range [][2]int{{0, 604}, {604, 1024}} {
			for col, id := range s.names {
				cell := image.Rect(s.edges[col], bounds[0], s.edges[col+1], bounds[1])
				crop := image.Rect(cell.Max.X, cell.Max.Y, cell.Min.X, cell.Min.Y)
				for y := cell.Min.Y; y < cell.Max.Y; y++ {
					for x := cell.Min.X; x < cell.Max.X; x++ {
						_, _, _, a := im.At(x, y).RGBA()
						if a >= 24*257 {
							crop.Min.X = min(crop.Min.X, x)
							crop.Min.Y = min(crop.Min.Y, y)
							crop.Max.X = max(crop.Max.X, x+1)
							crop.Max.Y = max(crop.Max.Y, y+1)
						}
					}
				}
				if crop.Dx() < 80 || crop.Dy() < 180 {
					panic("missing figure: " + id)
				}
				padX, padY := max(12, crop.Dy()/29), max(10, crop.Dy()/40)
				out := image.NewNRGBA(image.Rect(0, 0, crop.Dx()+padX*2, crop.Dy()+padY*2))
				for y := crop.Min.Y; y < crop.Max.Y; y++ {
					for x := crop.Min.X; x < crop.Max.X; x++ {
						px := color.NRGBAModel.Convert(im.At(x, y)).(color.NRGBA)
						if px.A >= 5 {
							out.SetNRGBA(x-crop.Min.X+padX, y-crop.Min.Y+padY, px)
						}
					}
				}
				tier := "q"
				if row == 0 {
					tier = "detail"
				}
				dest := filepath.Join(os.Args[3], "desktop-pet-art-"+tier+"-"+id+".png")
				job, err := os.Create(dest)
				must(err)
				must((&png.Encoder{CompressionLevel: png.BestCompression}).Encode(job, out))
				must(job.Close())
				fmt.Printf("%s %dx%d\n", id, out.Bounds().Dx(), out.Bounds().Dy())
			}
		}
	}
}
func must(err error) {
	if err != nil {
		panic(err)
	}
}
