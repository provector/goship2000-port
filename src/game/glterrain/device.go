//go:build !headless || gl1

package glterrain

import (
	"fmt"
	"github.com/ebitengine/purego"
	"reflect"
	"runtime"
	"strings"
	"unsafe"
)

// Only the context thread may call these functions. Entry points are resolved
// after window creation and expire with it. GLsizei and GLint are 32-bit.
type api struct {
	GetStringi                                                                                 func(uint32, uint32) string
	GenerateMipmap                                                                             func(uint32)
	BlendFuncSeparate                                                                          func(uint32, uint32, uint32, uint32)
	BlendFunc                                                                                  func(uint32, uint32)
	DepthMask                                                                                  func(uint8)
	DrawBuffers                                                                                func(int32, *uint32)
	TransformFeedbackVaryings                                                                  func(uint32, int32, **byte, uint32)
	BeginTransformFeedback                                                                     func(uint32)
	EndTransformFeedback                                                                       func()
	BindBufferBase                                                                             func(uint32, uint32, uint32)
	DrawArraysInstanced                                                                        func(uint32, int32, int32, int32)
	MapBufferRange                                                                             func(uint32, uintptr, uintptr, uint32) unsafe.Pointer
	UnmapBuffer                                                                                func(uint32) uint8
	GetString                                                                                  func(uint32) string
	GetError                                                                                   func() uint32
	GetIntegerv                                                                                func(uint32, *int32)
	GenBuffers, GenTextures, GenVertexArrays, GenFramebuffers, GenRenderbuffers                func(int32, *uint32)
	DeleteBuffers, DeleteTextures, DeleteVertexArrays, DeleteFramebuffers, DeleteRenderbuffers func(int32, *uint32)
	BindBuffer, BindTexture, BindFramebuffer, BindRenderbuffer                                 func(uint32, uint32)
	BindVertexArray, EnableVertexAttribArray, Enable, Disable, DepthFunc, Clear                func(uint32)
	BufferData                                                                                 func(uint32, uintptr, unsafe.Pointer, uint32)
	BufferSubData                                                                              func(uint32, uintptr, uintptr, unsafe.Pointer)
	VertexAttribPointer                                                                        func(uint32, int32, uint32, uint8, int32, uintptr)
	VertexAttribDivisor                                                                        func(uint32, uint32)
	DrawElementsInstanced                                                                      func(uint32, int32, uint32, uintptr, int32)
	CreateProgram                                                                              func() uint32
	CreateShader                                                                               func(uint32) uint32
	ShaderSource                                                                               func(uint32, int32, **byte, *int32)
	CompileShader, LinkProgram, DeleteShader, DeleteProgram, UseProgram                        func(uint32)
	GetShaderiv, GetProgramiv                                                                  func(uint32, uint32, *int32)
	GetShaderInfoLog, GetProgramInfoLog                                                        func(uint32, int32, *int32, *byte)
	AttachShader                                                                               func(uint32, uint32)
	GetUniformLocation                                                                         func(uint32, string) int32
	Uniform4fv                                                                                 func(int32, int32, *float32)
	Uniform1i                                                                                  func(int32, int32)
	ActiveTexture                                                                              func(uint32)
	TexParameteri                                                                              func(uint32, uint32, int32)
	TexSubImage2D                                                                              func(uint32, int32, int32, int32, int32, int32, uint32, uint32, unsafe.Pointer)
	TexImage2D                                                                                 func(uint32, int32, int32, int32, int32, int32, uint32, uint32, unsafe.Pointer)
	FramebufferTexture2D                                                                       func(uint32, uint32, uint32, uint32, int32)
	RenderbufferStorage                                                                        func(uint32, uint32, int32, int32)
	FramebufferRenderbuffer                                                                    func(uint32, uint32, uint32, uint32)
	CheckFramebufferStatus                                                                     func(uint32) uint32
	Viewport, Scissor                                                                          func(int32, int32, int32, int32)
	BlitFramebuffer                                                                            func(int32, int32, int32, int32, int32, int32, int32, int32, uint32, uint32)
	ClearColor                                                                                 func(float32, float32, float32, float32)
	ReadPixels                                                                                 func(int32, int32, int32, int32, uint32, uint32, unsafe.Pointer)
	Finish, Flush                                                                              func()
}
type timers struct {
	GetQueryObjectuiv         func(uint32, uint32, *uint32)
	GenQueries, DeleteQueries func(int32, *uint32)
	BeginQuery                func(uint32, uint32)
	EndQuery                  func(uint32)
	GetQueryObjectui64v       func(uint32, uint32, *uint64)
}

// Uniform locations belong to a linked program, even with identical vertices.
type worldProgram struct {
	id                                          uint32
	actor, uniforms, diagnostic, groundLocation int32
}

type Device struct {
	full, plain worldProgram
	grain, wave uint32

	composition, overlay uint32
	placement            int32

	clock drawClock
	// These two hot calls take integer arguments and buffer offsets only.
	// Dispatch directly to avoid reflective argument slices for each mesh.
	instancePointer, drawIndexed uintptr
	patterns, contours           uint32
	onset                        float32
	fog                          paletteCache

	api
	timers
	ES, Timed                         bool
	vao, vbo, ebo, instances, palette uint32
	weatherVAO                        uint32

	world  *Terrain
	colors [1024]byte
}
type Lookup func(string) unsafe.Pointer

func bind(dst any, get Lookup) error {
	v := reflect.ValueOf(dst).Elem()
	for i := range v.NumField() {
		name := "gl" + v.Type().Field(i).Name
		p := get(name)
		if p == nil {
			return fmt.Errorf("required %s unavailable", name)
		}
		purego.RegisterFunc(v.Field(i).Addr().Interface(), uintptr(p))
	}
	return nil
}
func Open(get Lookup) (*Device, error) {
	d := &Device{onset: -1}
	if e := bind(&d.api, get); e != nil {
		return nil, e
	}
	d.instancePointer = uintptr(get("glVertexAttribPointer"))
	d.drawIndexed = uintptr(get("glDrawElementsInstanced"))
	version := d.GetString(0x1f02)
	d.ES = strings.Contains(version, "OpenGL ES")
	var major, minor, limit int32
	d.GetIntegerv(0x821b, &major)
	d.GetIntegerv(0x821c, &minor)
	d.GetIntegerv(0xd33, &limit)
	if major < 3 || (!d.ES && major == 3 && minor < 3) {
		return nil, fmt.Errorf("require GL 3.3 core or ES 3.0, have %s", version)
	}
	d.Timed = d.initClock(get)
	fmt.Printf("GL5 driver %s / %s / %s / GLSL %s / max texture %d / timer %v\n", d.GetString(0x1f00), d.GetString(0x1f01), version, d.GetString(0x8b8c), limit, d.Timed)
	var e error
	d.full, e = d.linkWorld(fragmentShader)
	if e != nil {
		return nil, e
	}
	if e = d.openComposition(); e != nil {
		d.Close()
		return nil, e
	}
	// V3D pays for the surface shader even when all detail uniforms are zero.
	// An optional specialization leaves the full program as a safe fallback.
	if d.ES {
		d.plain, e = d.linkWorld("#define PLAIN_WORLD\n" + fragmentShader)
		if e != nil {
			fmt.Printf("GLES plain world unavailable, using full shader: %v\n", e)
		}
	}
	d.GenVertexArrays(1, &d.weatherVAO)
	d.GenTextures(1, &d.palette)
	d.ActiveTexture(0x84c0)
	if e = d.Check(); e != nil {
		d.Close()
		return nil, e
	}
	return d, nil
}
func (d *Device) linkWorld(fragment string) (worldProgram, error) {
	id, err := d.link(vertexShader, fragment, false)
	if err != nil {
		return worldProgram{}, err
	}
	d.UseProgram(id)
	for i, name := range [...]string{"paletteTex", "patterns", "behind", "contours", "grain", "wave"} {
		d.Uniform1i(d.GetUniformLocation(id, name), int32(i))
	}
	d.UseProgram(0)
	return worldProgram{
		id:             id,
		actor:          d.GetUniformLocation(id, "actor[0]"),
		uniforms:       d.GetUniformLocation(id, "frame[0]"),
		diagnostic:     d.GetUniformLocation(id, "mode"),
		groundLocation: d.GetUniformLocation(id, "detail[0]"),
	}, nil
}

func (d *Device) Check() error {
	if c := d.GetError(); c != 0 {
		return fmt.Errorf("OpenGL error %04x", c)
	}
	return nil
}
func (d *Device) link(v, f string, probe bool) (uint32, error) {
	pre := "#version 330 core\n"
	if d.ES {
		pre = "#version 300 es\nprecision highp float;\nprecision highp int;\n"
	}
	p := d.CreateProgram()
	var log [2048]byte
	var ok, n int32
	for i, source := range []string{v, f} {
		k := d.CreateShader(uint32(0x8b31 - i))
		str := []byte(pre + source + "\x00")
		ptr := &str[0]
		d.ShaderSource(k, 1, &ptr, nil)
		runtime.KeepAlive(str)
		d.CompileShader(k)
		d.GetShaderiv(k, 0x8b81, &ok)
		if ok == 0 {
			d.GetShaderInfoLog(k, int32(len(log)), &n, &log[0])
			d.DeleteShader(k)
			d.DeleteProgram(p)
			return 0, fmt.Errorf("shader %d: %s", i, log[:n])
		}
		d.AttachShader(p, k)
		d.DeleteShader(k)
	}
	if probe {
		varying := []byte("gl_Position\x00")
		ptr := &varying[0]
		d.TransformFeedbackVaryings(p, 1, &ptr, 0x8c8c)
		runtime.KeepAlive(varying)
	}
	d.LinkProgram(p)
	d.GetProgramiv(p, 0x8b82, &ok)
	if ok == 0 {
		d.GetProgramInfoLog(p, int32(len(log)), &n, &log[0])
		d.DeleteProgram(p)
		return 0, fmt.Errorf("link: %s", log[:n])
	}
	return p, nil
}
func (d *Device) FailureProbe() error {
	p, e := d.link("invalid shader", fragmentShader, false)
	if e == nil {
		d.DeleteProgram(p)
		return fmt.Errorf("invalid shader accepted")
	}
	if _, err := Open(func(string) unsafe.Pointer { return nil }); err == nil {
		return fmt.Errorf("missing loader accepted")
	}
	return d.Check()
}
func (d *Device) release() {
	if d.contours != 0 {
		d.DeleteTextures(1, &d.contours)
		d.contours = 0
	}
	if d.vao != 0 {
		if d.world != nil {
			d.world.actors.release(d)
		}
		d.DeleteVertexArrays(1, &d.vao)
		d.DeleteBuffers(1, &d.vbo)
		d.DeleteBuffers(1, &d.ebo)
		d.DeleteBuffers(1, &d.instances)
		d.vao = 0
		d.world = nil
	}
}
func (d *Device) Close() {
	d.ResetClock()
	d.release()
	if d.plain.id != 0 {
		d.DeleteProgram(d.plain.id)
		d.plain = worldProgram{}
	}
	if d.full.id != 0 {
		d.DeleteProgram(d.full.id)
		d.DeleteProgram(d.composition)
		d.DeleteTextures(1, &d.overlay)
		d.DeleteTextures(1, &d.palette)
		if d.wave != 0 {
			d.DeleteTextures(1, &d.wave)
			d.wave = 0
		}
		if d.grain != 0 {
			d.DeleteTextures(1, &d.grain)
			d.grain = 0
		}
		if d.weatherVAO != 0 {
			d.DeleteVertexArrays(1, &d.weatherVAO)
			d.weatherVAO = 0
		}
		if d.patterns != 0 {
			d.DeleteTextures(1, &d.patterns)
			d.patterns = 0
		}
		d.full = worldProgram{}
	}
}

const array = 0x8892
const tex = 0xde1
const fb = 0x8d40
const rb = 0x8d41

func (d *Device) Upload(t *Terrain) error {
	if len(t.Vertices) == 0 || len(t.Indices) == 0 {
		return fmt.Errorf("empty terrain")
	}
	old := *d
	d.contours = 0
	if len(t.contours) > 0 {
		d.GenTextures(1, &d.contours)
		d.BindTexture(tex, d.contours)
		for _, k := range []uint32{0x2800, 0x2801} {
			d.TexParameteri(tex, k, 0x2600)
		}
		d.TexImage2D(tex, 0, 0x8814, 6, int32(len(t.contours)), 0, 0x1908, 0x1406, unsafe.Pointer(&t.contours[0]))
		d.BindTexture(tex, 0)
	}
	d.vao, d.vbo, d.ebo, d.instances = 0, 0, 0, 0
	d.GenVertexArrays(1, &d.vao)
	d.BindVertexArray(d.vao)
	d.GenBuffers(1, &d.vbo)
	d.BindBuffer(array, d.vbo)
	d.BufferData(array, uintptr(t.Stats.VBO), unsafe.Pointer(&t.Vertices[0]), 0x88e4)
	d.GenBuffers(1, &d.ebo)
	d.BindBuffer(0x8893, d.ebo)
	d.BufferData(0x8893, uintptr(t.Stats.EBO), unsafe.Pointer(&t.Indices[0]), 0x88e4)
	d.VertexAttribPointer(0, 4, 0x1406, 0, 32, 0)
	d.VertexAttribPointer(1, 4, 0x1406, 0, 32, 16)
	d.GenBuffers(1, &d.instances)
	d.BindBuffer(array, d.instances)
	d.BufferData(array, uintptr(t.Stats.InstanceBytes), nil, 0x88e8)
	d.VertexAttribPointer(2, 4, 0x1406, 0, 16, 0)
	d.VertexAttribDivisor(2, 1)
	for i := range uint32(3) {
		d.EnableVertexAttribArray(i)
	}
	d.BindVertexArray(0)
	d.BindBuffer(array, 0)
	if e := d.Check(); e != nil {
		d.world = nil // The old actors are still live on rollback.
		d.release()
		*d = old
		return e
	}
	old.release()
	d.world = t
	return nil
}
func (d *Device) image(id uint32, w, h int32, p unsafe.Pointer) {
	d.BindTexture(tex, id)
	for _, k := range []uint32{0x2800, 0x2801} {
		d.TexParameteri(tex, k, 0x2600)
	}
	d.TexImage2D(tex, 0, 0x8058, w, h, 0, 0x1908, 0x1401, p)
	d.BindTexture(tex, 0)
}
func (d *Device) Palette(c [1024]byte) {
	d.onset = -1
	d.fog.valid = false
	d.colors = c
	d.image(d.palette, 256, 1, unsafe.Pointer(&c[0]))
}

type Target struct {
	counted                     bool
	d                           *Device
	output, composed            uint32
	ready                       bool
	id, texture, depth, indices uint32
	W, H                        int32
}

func (d *Device) Target(w, h int) (*Target, error) {
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 {
		return nil, fmt.Errorf("invalid framebuffer size %dx%d", w, h)
	}
	t := &Target{d: d, W: int32(w), H: int32(h)}
	d.GenFramebuffers(1, &t.id)
	d.BindFramebuffer(fb, t.id)
	d.GenTextures(1, &t.texture)
	d.image(t.texture, t.W, t.H, nil)
	d.FramebufferTexture2D(fb, 0x8ce0, tex, t.texture, 0)
	d.GenTextures(1, &t.indices)
	d.BindTexture(tex, t.indices)
	for _, k := range []uint32{0x2800, 0x2801} {
		d.TexParameteri(tex, k, 0x2600)
	}
	d.TexImage2D(tex, 0, 0x822b, t.W, t.H, 0, 0x8227, 0x1401, nil) // RG8 index, fog band
	d.BindTexture(tex, 0)
	d.FramebufferTexture2D(fb, 0x8ce1, tex, t.indices, 0)
	d.GenRenderbuffers(1, &t.depth)
	d.BindRenderbuffer(rb, t.depth)
	d.RenderbufferStorage(rb, 0x81a6, t.W, t.H)
	d.FramebufferRenderbuffer(fb, 0x8d00, rb, t.depth)
	status := d.CheckFramebufferStatus(fb)
	d.BindRenderbuffer(rb, 0)
	d.BindFramebuffer(fb, 0)
	if status != 0x8cd5 {
		for i := 0; i < 8 && d.GetError() != 0; i++ {
		}
		t.Close()
		return nil, fmt.Errorf("incomplete target %x", status)
	}
	if e := d.Check(); e != nil {
		t.Close()
		return nil, e
	}
	return t, nil
}
func (t *Target) Close() {
	if t.id != 0 {
		d := t.d
		d.BindFramebuffer(fb, 0)
		d.DeleteFramebuffers(1, &t.id)
		d.DeleteFramebuffers(1, &t.output)
		d.DeleteTextures(1, &t.composed)
		d.DeleteTextures(1, &t.texture)
		d.DeleteTextures(1, &t.indices)
		d.DeleteRenderbuffers(1, &t.depth)
		t.id = 0
	}
}
func (t *Target) Present(w, h int32) {
	d := t.d
	d.BindFramebuffer(0x8ca8, t.id)
	d.BindFramebuffer(0x8ca9, 0)
	d.BlitFramebuffer(0, 0, t.W, t.H, 0, 0, w, h, 0x4000, 0x2600)
	d.BindFramebuffer(fb, 0)
}
func (t *Target) Pixels() []byte {
	d := t.d
	b := make([]byte, 4*t.W*t.H)
	id := t.id
	if t.ready {
		id = t.output
	}
	d.BindFramebuffer(fb, id)
	d.ReadPixels(0, 0, t.W, t.H, 0x1908, 0x1401, unsafe.Pointer(&b[0]))
	d.BindFramebuffer(fb, 0)
	row := int(4 * t.W)
	tmp := make([]byte, row)
	for i, j := 0, len(b)-row; i < j; i, j = i+row, j-row {
		copy(tmp, b[i:i+row])
		copy(b[i:], b[j:j+row])
		copy(b[j:], tmp)
	}
	return b
}

// Timestamps are read only after the measured batch, off the live draw path.
func (d *Device) Queries(n int) []uint32 {
	if !d.Timed {
		return nil
	}
	q := make([]uint32, n)
	d.GenQueries(int32(n), &q[0])
	return q
}
func (d *Device) StartQuery(q uint32) { d.BeginQuery(0x88bf, q) }
func (d *Device) StopQuery()          { d.EndQuery(0x88bf) }
func (d *Device) Results(q []uint32) []uint64 {
	ns := make([]uint64, len(q))
	for i, id := range q {
		d.GetQueryObjectui64v(id, 0x8866, &ns[i])
	}
	if len(q) > 0 {
		d.DeleteQueries(int32(len(q)), &q[0])
	}
	return ns
}
