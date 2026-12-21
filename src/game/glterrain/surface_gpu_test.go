//go:build !headless

package glterrain

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"runtime"
	"strings"
	"testing"
)

// Cross the two measured one-dimensional curves in all four limit modes.
// Exercise the shipping shader, including Infinite, without a scene fixture.
func TestGroundDetailGPU(t *testing.T) {
	if os.Getenv("GOSHIP2000_GL_PROBE") != "1" {
		t.Skip("requires GL context")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagWindowUnfocused)
	rl.InitWindow(64, 64, "Surface fades")
	defer rl.CloseWindow()
	d, err := Open(rl.GetProcAddress)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		d.Close()
		if d.full.id != 0 || d.plain.id != 0 {
			t.Error("world program not released")
		}
		if d.wave != 0 {
			t.Error("mask not released")
		}
	}()
	// Exercise the GLES specialization on desktop drivers too.
	if !d.ES {
		d.plain, err = d.linkWorld("#define PLAIN_WORLD\n" + fragmentShader)
		if err != nil {
			t.Fatal(err)
		}
	}
	if d.plain.id == 0 || d.plain.id == d.full.id || d.plain.actor < 0 || d.plain.uniforms < 0 || d.plain.diagnostic < 0 {
		t.Fatal("plain world bindings", d.plain)
	}
	if d.wave != 0 || d.grain != 0 {
		t.Fatal("eager masks")
	}
	d.bindMask(0x84c5, &d.wave, surfaceMasks)
	id := d.wave
	d.bindMask(0x84c5, &d.wave, surfaceMasks)
	if id == 0 || id != d.wave {
		t.Fatal("wave lifetime")
	}
	dst, err := d.Target(4, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	_, part, ok := strings.Cut(fragmentShader, "float surfaceFade(")
	if !ok {
		t.Fatal("fade function missing")
	}
	fn, _, ok := strings.Cut(part, "\n}")
	if !ok {
		t.Fatal("incomplete fade function")
	}
	program, err := d.link("void main(){gl_Position=vec4(gl_VertexID==1?3.:-1.,gl_VertexID==2?3.:-1.,0.,1.);}",
		"float surfaceFade("+fn+"\n}"+`
 uniform vec4 inputs[2];
 layout(location=0) out vec4 result;
 void main(){
 float f=surfaceFade(inputs[0],inputs[1].x);
 result=vec4(abs(f-inputs[1].y)<=.000001?1.:0.,0.,0.,1.);
 }`, false)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteProgram(program)
	d.BindVertexArray(d.weatherVAO)
	d.UseProgram(program)
	d.Viewport(0, 0, 4, 4)
	d.Disable(0x0b71)
	loc := d.GetUniformLocation(program, "inputs[0]")
	heights := map[float32]float32{0: 1, 26: 1, 179: 1, 180: 1, 181: .999792824074, 240: .5, 299: .000207175926, 300: 0, 301: 0, 600: 0, 10000: 0}
	distances := map[float32]float32{0: 1, 104: 1, 105: 1, 106: .999921374265, 120: .983158852981, 202.5: .5, 299: .0000786257354, 300: 0, 301: 0, 500: 0, 5000: 0}
	for _, a := range []float32{0, 300} {
		for _, r := range []float32{0, 300} {
			for h, height := range heights {
				for x, distance := range distances {
					want := float32(1)
					if a != 0 {
						want *= height
					}
					if r != 0 {
						want *= distance
					}
					input := [8]float32{h, a, r, 1, x, want}
					d.Uniform4fv(loc, 2, &input[0])
					d.BindFramebuffer(fb, dst.id)
					d.DrawArraysInstanced(4, 0, 3, 1)
					if dst.Pixels()[0] != 255 {
						t.Fatal(input)
					}
				}
			}
		}
	}
	if err = d.Check(); err != nil {
		t.Fatal(err)
	}

}
