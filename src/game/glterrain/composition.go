//go:build !headless || gl1

package glterrain

import (
	"fmt"
	r "gunship2000-assets/game/render3d"
	"unsafe"
)

// The first two 320x200 planes carry VGA ink and coverage operations. The
// next row holds the confirmation map. Active storms append one logical
// write-count plane and one prepared lookup row. The world and sight remain
// separate, full precision inputs, never attachments of the output FBO.
const composeVertex = `
void main(){
 gl_Position=vec4(vec2((gl_VertexID<<1)&2,gl_VertexID&2)*2.-1.,0.,1.);
}`
const composeFragment = `
uniform highp sampler2D paletteTex,mainRGB,mainInk,panelRGB,panelInk,layer;
uniform vec4 placement[2]; // picture top, height, shake, prompt base; panel origin
layout(location=0) out vec4 result;
int inkAt(ivec2 p){return int(round(texelFetch(layer,p,0).r*255.));}
vec4 lookup(int i){return texelFetch(paletteTex,ivec2(i&255,0),0);}
// The source zero-word remap alternates after its first application.
 // Counted hits share the original palette band and precede the weather.
 void resolve(inout vec4 value,inout int i,vec2 packedInk,int flag){
  ivec2 ink=ivec2(round(packedInk*255.));
  i=ink.x;
  int band=ink.y&15;
  if((int(placement[1].w)&flag)!=0 && i>=96 && ink.y>=16){
    i=(i|2)-1;
    if((ink.y&16)==0)i=(i|2)-1;
    // A remap changes the ink behind the haze. Replacing the complete
    // colour here would cut clear moving holes in the fog. Preserve the
    // scattered light and apply just the transmitted change of colour.
    if(flag==1 && value.a<1.){
      value.rgb=clamp(value.rgb+value.a*(lookup(i).rgb-lookup(ink.x).rgb),0.,1.);
    }else{
      value=texelFetch(paletteTex,ivec2(i,band),0);
    }
  }
  // Weather, aperture and window operations consume the resolved index.
  if(band!=0)i=int(round(texelFetch(paletteTex,ivec2(i,band),0).a*255.));
 }
void main(){
 ivec2 size=textureSize(mainRGB,0);
 ivec2 p=ivec2(gl_FragCoord.xy);
 int top=int(placement[0].x),height=int(placement[0].y);
 int y=size.y-1-p.y-top;
 if(y<0||y>=height){result=vec4(0.,0.,0.,1.);return;}
 int shift=int(placement[0].z);
 y+=shift;p.y-=shift;
 if(y>=height){result=lookup(0);return;}
 ivec2 cell=ivec2((p.x*320+(size.x==400?80:0))/size.x,y*200/height);
 int op=inkAt(cell+ivec2(0,200));
 int i=inkAt(cell);
 vec4 value;
 if((op&3)==0){value=lookup(i);}
 else{
  value=texelFetch(mainRGB,p,0);
  vec2 source=texelFetch(mainInk,p,0).rg;
  // Non-indexed precipitation sits in front of the historical world.
  // Keep the previous representative sky ink for later window lookups.
  bool stroke=source.x==0. && source.y==1.;
  if(stroke)i=166;else resolve(value,i,source,1);
  if(!stroke && placement[1].z>0.){
    int hits=inkAt(cell+ivec2(0,401));
    if(hits>0){
      for(int j=0;j<hits;j++) i=inkAt(ivec2(i,601));
      value=lookup(i);
    }
  }
  if((op&3)==2 && (i&240)==96){ i=(i&15)|24;value=lookup(i); }
 }
 if((op&4)!=0){
   ivec2 at=p-ivec2(placement[1].xy);
   vec4 panel=texelFetch(panelRGB,at,0);
   if(panel.a>.5){
     value=panel;
     resolve(value,i,texelFetch(panelInk,at,0).rg,2);
   }
 }
 if((op&8)!=0){i=inkAt(ivec2(i,400))+21;value=lookup(i);}
 if((op&32)!=0){i=inkAt(ivec2(i&255,400))+232;value=lookup(i);}
 if((op&64)!=0){i=inkAt(ivec2(i&255,400))+200;value=lookup(i);}
 if((op&16)!=0)value=lookup(inkAt(ivec2(i&255,400))+int(placement[0].w));
 result=vec4(value.rgb,1.);
}`

func (d *Device) openComposition() error {
	p, e := d.link(composeVertex, composeFragment, false)
	if e != nil {
		return e
	}
	d.composition = p
	d.UseProgram(p)
	for i, name := range []string{"paletteTex", "mainRGB", "mainInk", "panelRGB", "panelInk", "layer"} {
		d.Uniform1i(d.GetUniformLocation(p, name), int32(i))
	}
	d.placement = d.GetUniformLocation(p, "placement[0]")
	d.UseProgram(0)
	d.GenTextures(1, &d.overlay)
	d.BindTexture(tex, d.overlay)
	for _, k := range []uint32{0x2800, 0x2801} {
		d.TexParameteri(tex, k, 0x2600)
	}
	d.TexImage2D(tex, 0, 0x8229, 320, 602, 0, 0x1903, 0x1401, nil)
	d.BindTexture(tex, 0)
	return d.Check()
}

// FlightTarget allocates and validates all resolution-dependent attachments
// before replacing the opening set. Pure world viewers do not pay this cost.
func (d *Device) FlightTarget(w, h int) (*Target, error) {
	t, e := d.Target(w, h)
	if e != nil {
		return nil, e
	}
	d.GenFramebuffers(1, &t.output)
	d.GenTextures(1, &t.composed)
	d.image(t.composed, t.W, t.H, nil)
	d.BindFramebuffer(fb, t.output)
	d.FramebufferTexture2D(fb, 0x8ce0, tex, t.composed, 0)
	status := d.CheckFramebufferStatus(fb)
	d.BindFramebuffer(fb, 0)
	if e = d.Check(); e != nil || status != 0x8cd5 || t.output == 0 {
		t.Close()
		return nil, fmt.Errorf("flight composition framebuffer %x: %v", status, e)
	}
	return t, nil
}

type Layer struct {
	Pixels                     [320 * 602]byte
	Weather                    bool
	Top, Height, Shift, Prompt int
	Panel                      *Target
	Left, Bottom               int
}

func (t *Target) Compose(l *Layer) {
	d := t.d
	panel := l.Panel
	if panel == nil {
		panel = t
	}
	d.BindFramebuffer(fb, t.output)
	d.Viewport(0, 0, t.W, t.H)
	d.Disable(0xbe2)
	d.Disable(0xbd0)
	d.UseProgram(d.composition)
	u := [8]float32{float32(l.Top), float32(l.Height), float32(l.Shift), float32(l.Prompt), float32(l.Left), float32(l.Bottom)}
	if t.counted {
		u[7] = 1
	}
	if panel.counted {
		u[7] += 2
	}
	rows := int32(401)
	if l.Weather {
		u[6] = 1
		rows = 602
	}
	d.Uniform4fv(d.placement, 2, &u[0])
	for i, id := range [...]uint32{d.palette, t.texture, t.indices, panel.texture, panel.indices, d.overlay} {
		d.ActiveTexture(0x84c0 + uint32(i))
		d.BindTexture(tex, id)
	}
	d.TexSubImage2D(tex, 0, 0, 0, 320, rows, 0x1903, 0x1401, unsafe.Pointer(&l.Pixels[0]))
	d.BindVertexArray(d.vao)
	d.DrawArraysInstanced(4, 0, 3, 1)
	d.BindVertexArray(0)
	for i := 5; i >= 0; i-- {
		d.ActiveTexture(0x84c0 + uint32(i))
		d.BindTexture(tex, 0)
	}
	d.UseProgram(0)
	d.Enable(0xbe2)
	d.Enable(0xbd0)
	d.BindFramebuffer(fb, 0)
	t.ready = true
}

// The negative viewport origin preserves the original lens and sample
// positions inside the small attachment. A model portrait has no backdrop.
func (t *Terrain) Panel(s r.Scene, models []r.ModelPreview, renderer *r.Renderer, visual *r.VisualState) Batch {
	w, h := s.Dimensions()
	a := t.PrepareWorld(s, 0, 0, w, h)
	a.panel = true
	if len(models) > 0 {
		a.portrait = true
		a.Counts = Counts{}
		for i := range t.parts {
			t.parts[i].Cells = t.parts[i].Cells[:0]
		}
		t.visible = t.visible[:0]
		for i := range 3 {
			for j := range 3 {
				a.values[8+4*i+j] = 0
			}
			a.values[8+5*i] = 1
		}
		s.Instances = make([]r.Instance, len(models))
		for i, m := range models {
			s.Instances[i] = r.Instance{ID: m.ID, MutableModel: m.MutableModel, GeometryID: m.GeometryID, ModelID: m.ModelID, Angles: m.Angles, Pose: r.Pose{H0: uint32(m.Translation[0]), Height: uint16(m.Translation[1]), H1: uint32(m.Translation[2])}}
		}
	}
	t.Actors(&a, renderer, &s, visual)
	return a
}
