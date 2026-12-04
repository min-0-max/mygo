//go:build darwin

package metal

// A frameSurface is an IOSurface that a frame draws into through the
// Metal texture over it, and that the layer shows as its contents.
//
// The layer is a plain CALayer and not a CAMetalLayer: a frame that has to
// show with the application's Core Animation transaction, as one resizing
// the layer does, would present its drawable with the transaction
// (presentsWithTransaction), and while a layer does so each commit of the
// application's transactions waits for the render server to answer, which
// can stall for tens of milliseconds with the main thread waiting. Setting
// the contents of a layer is a change of the transaction like any other,
// committed without that wait, and shows in the same commit as the
// geometry changed with it. A frame's command buffer is scheduled before
// its surface is set (frame): the GPU runs the commands scheduled, of all
// processes, in that order, so the render server, which reads the surface
// after the commit, reads the frame drawn.
type frameSurface struct {
	io, tex id // the IOSurface and the texture over it, retained
	w, h    int
	wide    bool
}

// IOSurface's properties (load) and the pixel formats of its frames.
var (
	surfaceWidth, surfaceHeight, surfaceBytesPerElement, surfacePixelFormat id
	surfaceColorSpace                                                       id
	// srgbList and extendedSRGBList are the color spaces of the frames'
	// surfaces, as the property lists that surfaces carry.
	srgbList, extendedSRGBList id
)

const (
	surfaceFormatBGRA8      = 'B'<<24 | 'G'<<16 | 'R'<<8 | 'A' // kCVPixelFormatType_32BGRA
	surfaceFormatRGBA16Half = 'R'<<24 | 'G'<<16 | 'h'<<8 | 'A' // kCVPixelFormatType_64RGBAHalf
)

// surface returns a surface of w×h pixels, wide or not, that no frame
// shows and the render server reads no more, made if there is none. A
// surface of another size or format that is free goes.
func (r *Renderer) surface(w, h int, wide bool) *frameSurface {
	var found *frameSurface
	kept := r.surfaces[:0]
	for _, s := range r.surfaces {
		free := s.io != r.shown && sendMain(s.io, "isInUse")&0xff == 0
		switch {
		case found == nil && free && s.w == w && s.h == h && s.wide == wide:
			found = s
		case free && (s.w != w || s.h != h || s.wide != wide):
			r.dropSurface(s)
			continue
		}
		kept = append(kept, s)
	}
	r.surfaces = kept
	if found != nil {
		return found
	}
	s := r.newSurface(w, h, wide)
	if s != nil {
		r.surfaces = append(r.surfaces, s)
	}
	return s
}

// newSurface makes a surface of w×h pixels, holding the colors outside
// the sRGB gamut if wide, or returns nil if the system makes none.
func (r *Renderer) newSurface(w, h int, wide bool) *frameSurface {
	format, bytes, pixelFormat, space := uintptr(surfaceFormatBGRA8), uintptr(4), uintptr(pixelFormatBGRA8Unorm), srgbList
	if wide {
		format, bytes, pixelFormat, space = surfaceFormatRGBA16Half, 8, pixelFormatRGBA16Float, extendedSRGBList
	}
	// The dictionary of the properties belongs to this thread alone, as a
	// Foundation collection does (mainthread.CallingThreadReceivers); the
	// messages to IOSurfaces run on the main thread: Apple documents them
	// as safe on no other thread.
	number := func(v uintptr) id { return send(class("NSNumber"), "numberWithUnsignedLong:", v) }
	props := send(send(class("NSMutableDictionary"), "alloc"), "init")
	send(props, "setObject:forKey:", number(uintptr(w)), surfaceWidth)
	send(props, "setObject:forKey:", number(uintptr(h)), surfaceHeight)
	send(props, "setObject:forKey:", number(bytes), surfaceBytesPerElement)
	send(props, "setObject:forKey:", number(format), surfacePixelFormat)
	io := newIOSurface(props)
	release(&props)
	if io == 0 {
		return nil
	}
	// Core Animation shows the surface's pixels in its color space.
	sendMain(io, "setAttachment:forKey:", space, surfaceColorSpace)
	desc := send(class("MTLTextureDescriptor"), "texture2DDescriptorWithPixelFormat:width:height:mipmapped:", pixelFormat, uintptr(w), uintptr(h), 0)
	// Effects read their backdrops from the frame's target.
	send(desc, "setUsage:", usageRenderTarget|usageShaderRead)
	tex := send(r.device, "newTextureWithDescriptor:iosurface:plane:", desc, io, 0)
	if tex == 0 {
		release(&io)
		return nil
	}
	return &frameSurface{io: io, tex: tex, w: w, h: h, wide: wide}
}

// dropSurface lets go of s; the layer keeps the one it shows, and the
// damage ages the texture of one they track (partIn).
func (r *Renderer) dropSurface(s *frameSurface) {
	release(&s.tex)
	release(&s.io)
}

// dropSurfaces lets go of the surfaces that the layer does not show, all
// of them if all.
func (r *Renderer) dropSurfaces(all bool) {
	kept := r.surfaces[:0]
	for _, s := range r.surfaces {
		if !all && s.io == r.shown {
			kept = append(kept, s)
			continue
		}
		r.dropSurface(s)
	}
	r.surfaces = kept
	if all {
		r.shown = 0
	}
}

// show sets the surface s as the layer's contents, in the transaction open
// on the main thread, or in the one Core Animation opens and commits at
// the end of the run loop's pass, and lets go of the surface shown before
// when the frames changed size or format.
func (r *Renderer) show(s *frameSurface) {
	sendMain(r.layer, "setContents:", s.io)
	before := r.shown
	r.shown = s.io
	// The surface shown before, of another size or format, draws no frame
	// again; the layer held it as its contents until now.
	kept := r.surfaces[:0]
	for _, o := range r.surfaces {
		if o.io == before && (o.w != s.w || o.h != s.h || o.wide != s.wide) {
			r.dropSurface(o)
			continue
		}
		kept = append(kept, o)
	}
	r.surfaces = kept
}

var (
	// newIOSurface returns a new IOSurface of the properties props,
	// retained, and renderEncoder a command buffer's encoder for a render
	// pass, autoreleased. The renderer never changes them; only tests
	// replace them, to stand for the system giving none.
	newIOSurface = func(props id) id {
		return sendMain(sendMain(class("IOSurface"), "alloc"), "initWithProperties:", props)
	}
	renderEncoder = func(cb, pass id) id { return send(cb, "renderCommandEncoderWithDescriptor:", pass) }
)

// Ready reports that a frame can draw at once: a frame never waits for a
// surface (gpuRenderer).
func (r *Renderer) Ready(func()) bool { return true }

// HoldFrames keeps the frame shown as drawn while the window holds its
// frames: the layer keeps its size as its view resizes, at the top left.
func (r *Renderer) HoldFrames(hold bool) {
	pool(func() {
		mask := uintptr(layerWidthSizable | layerHeightSizable)
		if hold {
			// The margin that grows is the one away from the top left,
			// whichever way the superlayer's y goes.
			mask = layerMaxXMargin | layerMinYMargin
			if byte(sendMain(r.superlayer, "isGeometryFlipped")) != 0 {
				mask = layerMaxXMargin | layerMaxYMargin
			}
		}
		sendMain(r.layer, "setAutoresizingMask:", mask)
	})
}
