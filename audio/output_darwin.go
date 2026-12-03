//go:build !ios

package audio

import (
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/darwin/mainthread"
)

// macOS plays through an Audio Queue on the default output, which follows
// it when it changes.

type audioStreamBasicDescription struct {
	sampleRate       float64
	formatID         uint32
	formatFlags      uint32
	bytesPerPacket   uint32
	framesPerPacket  uint32
	bytesPerFrame    uint32
	channelsPerFrame uint32
	bitsPerChannel   uint32
	reserved         uint32
}

type audioQueueBuffer struct {
	audioDataBytesCapacity uint32
	audioData              unsafe.Pointer
	audioDataByteSize      uint32
	userData               uintptr
	packetDescCapacity     uint32
	packetDescs            uintptr
	packetDescCount        uint32
}

const (
	kAudioFormatLinearPCM   = 0x6C70636D // 'lpcm'
	kAudioFormatFlagIsFloat = 1
	aqFrames                = 512 // per buffer: 10.7 ms, as many as hold ahead
	dispatchTimeNow         = 0
)

var (
	aqLoad sync.Once
	aqErr  error

	// The functions of Audio Queue Services, which run on the main thread
	// (mainthread.Forward).
	audioQueueNewOutput      uintptr
	audioQueueAllocateBuffer uintptr
	audioQueueEnqueueBuffer  uintptr
	audioQueueStart          uintptr
	audioQueueStop           uintptr
	audioQueueDispose        uintptr

	dispatchSemaphoreCreate func(value int) uintptr
	dispatchRelease         func(obj uintptr)

	// Called on every buffer, through a cCaller.
	dispatchSemaphoreWait uintptr
	dispatchTime          uintptr

	dispatchSemaphoreSignal uintptr // every queue's callback
)

func loadAudioToolbox() error {
	aqLoad.Do(func() {
		lib, err := purego.Dlopen("/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			aqErr = err
			return
		}
		for _, f := range []struct {
			addr *uintptr
			name string
		}{
			{&audioQueueNewOutput, "AudioQueueNewOutput"},
			{&audioQueueAllocateBuffer, "AudioQueueAllocateBuffer"},
			{&audioQueueEnqueueBuffer, "AudioQueueEnqueueBuffer"},
			{&audioQueueStart, "AudioQueueStart"},
			{&audioQueueStop, "AudioQueueStop"},
			{&audioQueueDispose, "AudioQueueDispose"},
		} {
			if *f.addr, err = purego.Dlsym(lib, f.name); err != nil {
				aqErr = err
				return
			}
		}
		mainthread.Bind(&dispatchSemaphoreCreate, purego.RTLD_DEFAULT, "dispatch_semaphore_create")
		mainthread.Bind(&dispatchRelease, purego.RTLD_DEFAULT, "dispatch_release")
		dispatchSemaphoreWait = cFunc(purego.RTLD_DEFAULT, "dispatch_semaphore_wait")
		dispatchSemaphoreSignal = cFunc(purego.RTLD_DEFAULT, "dispatch_semaphore_signal")
		dispatchTime = cFunc(purego.RTLD_DEFAULT, "dispatch_time")
	})
	return aqErr
}

// An aqDevice is an Audio Queue whose callback is
// dispatch_semaphore_signal, its semaphore the user data (C on arm64 and
// x86-64 ignores the queue and buffer passed after it), so no Go runs on
// the queue's thread. The queue plays buffers in order: each signal frees
// the oldest.
type aqDevice struct {
	q       uintptr
	sema    uintptr
	bufs    []*audioQueueBuffer
	next    int // the buffer written next, the oldest enqueued once all are
	queued  int // buffers enqueued before the queue started
	started bool
	c       cCaller
}

func openDevice(ahead time.Duration) (device, int, error) {
	if err := loadAudioToolbox(); err != nil {
		return nil, 0, err
	}
	desc := audioStreamBasicDescription{
		sampleRate:       sampleRate,
		formatID:         kAudioFormatLinearPCM,
		formatFlags:      kAudioFormatFlagIsFloat,
		bytesPerPacket:   channels * 4,
		framesPerPacket:  1,
		bytesPerFrame:    channels * 4,
		channelsPerFrame: channels,
		bitsPerChannel:   32,
	}
	n := max(2, int((int64(ahead)*sampleRate/int64(time.Second)+aqFrames-1)/aqFrames))
	// Fails only for a negative value.
	d := &aqDevice{sema: dispatchSemaphoreCreate(0), bufs: make([]*audioQueueBuffer, n)}
	if st := mainthread.Forward[int32](audioQueueNewOutput, &desc, dispatchSemaphoreSignal, d.sema, uintptr(0), uintptr(0), uint32(0), &d.q); st != 0 {
		dispatchRelease(d.sema)
		return nil, 0, fmt.Errorf("audio: AudioQueueNewOutput failed (OSStatus %d)", st)
	}
	for i := range d.bufs {
		if st := mainthread.Forward[int32](audioQueueAllocateBuffer, d.q, uint32(aqFrames*channels*4), &d.bufs[i]); st != 0 {
			d.close()
			return nil, 0, fmt.Errorf("audio: AudioQueueAllocateBuffer failed (OSStatus %d)", st)
		}
	}
	return d, aqFrames, nil
}

func (d *aqDevice) write(samples []float32) error {
	if d.started {
		// Wait for the oldest buffer to play.
		deadline := d.c.call(dispatchTime, dispatchTimeNow, uintptr(time.Second))
		if d.c.call(dispatchSemaphoreWait, d.sema, deadline) != 0 {
			// The queue stopped taking buffers, as when its device went.
			return fmt.Errorf("audio: the audio queue stopped")
		}
	}
	b := d.bufs[d.next]
	d.next = (d.next + 1) % len(d.bufs)
	copy(unsafe.Slice((*float32)(b.audioData), len(samples)), samples)
	b.audioDataByteSize = uint32(len(samples) * 4)
	if st := mainthread.Forward[int32](audioQueueEnqueueBuffer, d.q, b, uint32(0), uintptr(0)); st != 0 {
		return fmt.Errorf("audio: AudioQueueEnqueueBuffer failed (OSStatus %d)", st)
	}
	if !d.started {
		// Start once every buffer holds something, not to begin with an
		// underrun.
		if d.queued++; d.queued == len(d.bufs) {
			if st := mainthread.Forward[int32](audioQueueStart, d.q, uintptr(0)); st != 0 {
				return fmt.Errorf("audio: AudioQueueStart failed (OSStatus %d)", st)
			}
			d.started = true
		}
	}
	return nil
}

func (d *aqDevice) close() {
	// Synchronous: no callback runs once it returns.
	mainthread.Forward[int32](audioQueueStop, d.q, true)
	mainthread.Forward[int32](audioQueueDispose, d.q, true)
	// Never below its initial value, which dispatch_release requires.
	dispatchRelease(d.sema)
}
