package av1

// Accelerator decodes frames in place of the decoder.
type Accelerator interface {
	// NewSurface returns the memory for a frame of the given format.
	NewSurface(f AccelFormat) (any, error)
	// FreeSurface takes back a surface nothing needs any more. It may be called from any goroutine.
	FreeSurface(surface any)
	// Decode decodes one frame into its surface.
	Decode(f *AccelFrame) error
}

// AccelFormat is the format of the frames of a sequence.
type AccelFormat struct {
	// Width and Height are the largest frame size of the sequence.
	Width, Height int
	BitDepth      int
	Layout        int
}

// AccelTile is one tile of a frame.
type AccelTile struct {
	// Offset and Size locate the tile in the data of the frame.
	Offset, Size int
	Row, Col     int
}

// AccelFrame describes a frame to decode.
type AccelFrame struct {
	Surface any
	// Display receives the picture with film grain, nil when none is applied.
	Display any
	// Refs are the surfaces of the eight reference slots, nil for an empty one.
	Refs [8]any
	// Data holds the tiles one after another, valid during Decode.
	Data   []byte
	Tiles  []AccelTile
	Params AccelParams
}

// AccelParams are the parameters of a frame.
type AccelParams struct {
	Profile, BitDepth, Layout int
	MatrixCoefficients        int
	FullRange                 bool
	OrderHintBits             int

	StillPicture, SB128, FilterIntra, IntraEdgeFilter, InterIntraCompound, MaskedCompound bool
	DualFilter, OrderHintEnabled, JntComp, CdefEnabled, FilmGrainPresent                  bool
	RestorationEnabled, RefFrameMVsEnabled                                                bool

	// MaxWidth and MaxHeight are the largest frame size of the sequence.
	MaxWidth, MaxHeight int
	// Width is the frame width after superres.
	Width, Height, SuperResDenom int
	// RefWidth and RefHeight are the sizes of the reference slots.
	RefWidth, RefHeight [8]int
	// RefreshFlags has a bit for each reference slot the frame replaces.
	RefreshFlags int

	FrameType, OrderHint, PrimaryRefFrame int
	RefIdx                                [7]int

	ShowFrame, ShowableFrame, ErrorResilient, DisableCdfUpdate, ScreenContentTools bool
	ForceIntegerMV, IntraBC, SuperRes, HighPrecisionMV, SwitchableMotionMode       bool
	UseRefFrameMVs, RefreshContext, UniformTileSpacing, WarpedMotion               bool
	ReferenceSelect, ReducedTxSet, SkipMode                                        bool
	InterpFilter, TxMode                                                           int

	TileCols, TileRows, ContextUpdateTileID int
	// TileWidths and TileHeights are in superblocks.
	TileWidths, TileHeights []int

	FilterLevel                           [2]int
	FilterLevelU, FilterLevelV, Sharpness int
	DeltaEnabled, DeltaUpdate             bool
	RefDeltas                             [8]int
	ModeDeltas                            [2]int

	BaseQIdx, DeltaQYDC, DeltaQUDC, DeltaQUAC, DeltaQVDC, DeltaQVAC int
	QM                                                              bool
	QMY, QMU, QMV                                                   int

	DeltaQPresent, DeltaLFPresent, DeltaLFMulti bool
	DeltaQResLog2, DeltaLFResLog2               int

	SegEnabled, SegUpdateMap, SegTemporal, SegUpdateData bool
	// SegFeatureMask has a bit for each enabled feature of a segment, SegFeatureData their values.
	SegFeatureMask [8]uint8
	SegFeatureData [8][8]int

	CdefDamping, CdefBits           int
	CdefYStrengths, CdefUVStrengths [8]int

	// RestorationType is the FrameRestorationType of each plane: none, Wiener, self-guided or switchable.
	RestorationType [3]int
	// RestorationSize is the log2 of the restoration unit size of luma and chroma.
	RestorationSize [2]int

	GlobalMotionType    [7]int
	GlobalMotion        [7][6]int32
	GlobalMotionInvalid [7]bool

	// Grain tells whether film grain is applied, with the parameters that follow as coded in the stream.
	Grain                                                            bool
	GrainSeed, GrainScalingShift, GrainARCoeffLag, GrainARCoeffShift int
	GrainScaleShift                                                  int
	GrainChromaFromLuma, GrainOverlap, GrainClipToRestrictedRange    bool
	GrainNumY, GrainNumCb, GrainNumCr                                int
	GrainY                                                           [14][2]uint8
	GrainCb, GrainCr                                                 [10][2]uint8
	GrainARY                                                         [24]int8
	GrainARCb, GrainARCr                                             [25]int8
	GrainCbMult, GrainCbLumaMult, GrainCbOffset                      int
	GrainCrMult, GrainCrLumaMult, GrainCrOffset                      int
}

type accelPic struct{ m *picMem }

func (p *accelPic) mem() *picMem { return p.m }

func (d *Decoder) accelSurface(f AccelFormat) (*picMem, error) {
	s, err := d.Accel.NewSurface(f)
	if err != nil {
		return nil, err
	}

	m := &picMem{surface: s, free: d.Accel.FreeSurface}
	m.refs.Store(1)

	return m, nil
}

func (d *Decoder) accelSubmit() error {
	seq, hdr := d.seqHdr, d.frameHdr

	tiles, err := splitTiles(hdr, d.tiles, int(hdr.tiling.cols)*int(hdr.tiling.rows))
	if err != nil {
		return err
	}

	fr := &AccelFrame{Params: accelParams(seq, hdr, d.SkipFilmGrain)}

	for i := range numRefFrames {
		if p, ok := d.refs[i].pic.(*accelPic); ok {
			fr.Refs[i] = p.m.surface
		}

		if r := d.refs[i].frameHdr; r != nil {
			fr.Params.RefWidth[i], fr.Params.RefHeight[i] = r.width[1], r.height
		}
	}

	if isInterOrSwitch(hdr) {
		for _, r := range hdr.refidx {
			if fr.Refs[r] == nil {
				return errInvalid
			}
		}
	}

	d.accelData = d.accelData[:0]
	fr.Tiles = make([]AccelTile, len(tiles))

	for i, t := range tiles {
		cols := int(hdr.tiling.cols)
		fr.Tiles[i] = AccelTile{Offset: len(d.accelData), Size: len(t), Row: i / cols, Col: i % cols}
		d.accelData = append(d.accelData, t...)
	}

	fr.Data = d.accelData

	f := AccelFormat{Width: seq.maxWidth, Height: seq.maxHeight, BitDepth: fr.Params.BitDepth, Layout: seq.layout}

	cur, err := d.accelSurface(f)
	if err != nil {
		return err
	}

	fr.Surface = cur.surface
	shown := cur

	if fr.Params.Grain {
		if shown, err = d.accelSurface(f); err != nil {
			cur.release()

			return err
		}

		cur.acquire()
		shown.base = cur
		fr.Display = shown.surface
	}

	if err := d.Accel.Decode(fr); err != nil {
		if shown != cur {
			shown.release()
		}
		cur.release()

		return err
	}

	pic := &Picture{Width: hdr.width[1], Height: hdr.height, Layout: seq.layout, BitDepth: f.BitDepth, Surface: shown.surface, mem: shown}
	pic.ColorPrimaries, pic.Transfer, pic.MatrixCoeffs, pic.FullRange = seq.pri, seq.trc, seq.mtrx, seq.colorRange != 0

	if shown == cur {
		cur.acquire()
	}

	p := newPendingFrame()

	for i := range numRefFrames {
		if hdr.refreshFrameFlags&(1<<i) == 0 {
			continue
		}

		s := d.refs[i]
		s.out, s.pic, s.codedW, s.segmap, s.refmvs = p, &accelPic{cur}, hdr.width[0], nil, nil
		d.setRef(i, s)
		d.cdf[i] = nil
	}

	cur.release()

	if hdr.showFrame != 0 {
		p.hold()
		d.queue = append(d.queue, queuedFrame{p, d.sent})
	}

	p.finish(pic, nil)

	return nil
}

func accelParams(seq *sequenceHeader, hdr *frameHeader, skipGrain bool) AccelParams {
	lf, q, seg, dl := &hdr.loopfilter, &hdr.quant, &hdr.segmentation, &hdr.delta

	a := AccelParams{
		Profile: int(seq.profile), BitDepth: 8 + 2*int(seq.hbd), Layout: seq.layout,
		MatrixCoefficients: seq.mtrx, FullRange: seq.colorRange != 0, OrderHintBits: int(seq.orderHintNBits),

		StillPicture: seq.stillPicture != 0, SB128: seq.sb128 != 0, FilterIntra: seq.filterIntra != 0,
		IntraEdgeFilter: seq.intraEdgeFilter != 0, InterIntraCompound: seq.interIntra != 0, MaskedCompound: seq.maskedCompound != 0,
		DualFilter: seq.dualFilter != 0, OrderHintEnabled: seq.orderHint != 0, JntComp: seq.jntComp != 0,
		CdefEnabled: seq.cdef != 0, FilmGrainPresent: seq.filmGrainPresent != 0,
		RestorationEnabled: seq.restoration != 0, RefFrameMVsEnabled: seq.refFrameMvs != 0,

		MaxWidth: seq.maxWidth, MaxHeight: seq.maxHeight,
		Width: hdr.width[1], Height: hdr.height, SuperResDenom: int(hdr.superRes.widthScaleDenominator),
		RefreshFlags: int(hdr.refreshFrameFlags),

		FrameType: hdr.frameType, OrderHint: int(hdr.frameOffset), PrimaryRefFrame: int(hdr.primaryRefFrame),

		ShowFrame: hdr.showFrame != 0, ShowableFrame: hdr.showableFrame != 0, ErrorResilient: hdr.errorResilientMode != 0,
		DisableCdfUpdate: hdr.disableCdfUpdate != 0, ScreenContentTools: hdr.allowScreenContentTools != 0,
		ForceIntegerMV: hdr.forceIntegerMv != 0, IntraBC: hdr.allowIntrabc != 0, SuperRes: hdr.superRes.enabled != 0,
		HighPrecisionMV: hdr.hp != 0, SwitchableMotionMode: hdr.switchableMotionMode != 0,
		UseRefFrameMVs: hdr.useRefFrameMvs != 0, RefreshContext: hdr.refreshContext != 0,
		UniformTileSpacing: hdr.tiling.uniform != 0, WarpedMotion: hdr.warpMotion != 0,
		ReferenceSelect: hdr.switchableCompRefs != 0, ReducedTxSet: hdr.reducedTxtpSet != 0, SkipMode: hdr.skipModeEnabled != 0,
		InterpFilter: hdr.subpelFilterMode, TxMode: hdr.txfmMode,

		TileCols: int(hdr.tiling.cols), TileRows: int(hdr.tiling.rows), ContextUpdateTileID: int(hdr.tiling.update),

		FilterLevel:  [2]int{int(lf.levelY[0]), int(lf.levelY[1])},
		FilterLevelU: int(lf.levelU), FilterLevelV: int(lf.levelV), Sharpness: int(lf.sharpness),
		DeltaEnabled: lf.modeRefDeltaEnabled != 0, DeltaUpdate: lf.modeRefDeltaUpdate != 0,

		BaseQIdx: int(q.yac), DeltaQYDC: int(q.ydcDelta), DeltaQUDC: int(q.udcDelta), DeltaQUAC: int(q.uacDelta),
		DeltaQVDC: int(q.vdcDelta), DeltaQVAC: int(q.vacDelta),
		QM: q.qm != 0, QMY: int(q.qmY), QMU: int(q.qmU), QMV: int(q.qmV),

		DeltaQPresent: dl.q.present != 0, DeltaQResLog2: int(dl.q.resLog2),
		DeltaLFPresent: dl.lf.present != 0, DeltaLFResLog2: int(dl.lf.resLog2), DeltaLFMulti: dl.lf.multi != 0,

		SegEnabled: seg.enabled != 0, SegUpdateMap: seg.updateMap != 0, SegTemporal: seg.temporal != 0,
		SegUpdateData: seg.updateData != 0, SegFeatureMask: seg.segData.featureMask,

		CdefDamping: int(hdr.cdef.damping), CdefBits: int(hdr.cdef.nBits),

		RestorationSize: [2]int{int(hdr.restoration.unitSize[0]), int(hdr.restoration.unitSize[1])},
	}

	for i, r := range hdr.refidx {
		a.RefIdx[i] = int(r)
	}

	for i := range int(hdr.tiling.cols) {
		a.TileWidths = append(a.TileWidths, int(hdr.tiling.colStartSb[i+1])-int(hdr.tiling.colStartSb[i]))
	}

	for i := range int(hdr.tiling.rows) {
		a.TileHeights = append(a.TileHeights, int(hdr.tiling.rowStartSb[i+1])-int(hdr.tiling.rowStartSb[i]))
	}

	for i, v := range lf.modeRefDeltas.refDelta {
		a.RefDeltas[i] = int(v)
	}

	for i, v := range lf.modeRefDeltas.modeDelta {
		a.ModeDeltas[i] = int(v)
	}

	for i, s := range seg.segData.d {
		a.SegFeatureData[i] = [8]int{int(s.deltaQ), int(s.deltaLfYV), int(s.deltaLfYH), int(s.deltaLfU), int(s.deltaLfV), max(int(s.ref), 0), int(s.skip), int(s.globalmv)}
	}

	for i := range 8 {
		a.CdefYStrengths[i], a.CdefUVStrengths[i] = int(hdr.cdef.yStrength[i]), int(hdr.cdef.uvStrength[i])
	}

	for i, t := range hdr.restoration.typ {
		a.RestorationType[i] = [4]int{0, 3, 1, 2}[t&3]
	}

	for i := range refsPerFrame {
		w := hdr.gmv[i]
		a.GlobalMotionType[i], a.GlobalMotion[i] = w.typ, w.matrix
		a.GlobalMotionInvalid[i] = w.typ != wmTypeIdentity && getShearParams(&w)
	}

	if !hasFilmGrain(hdr) || skipGrain {
		return a
	}

	g := &hdr.filmGrain.data

	a.Grain, a.GrainSeed = true, int(g.seed)
	a.GrainScalingShift, a.GrainARCoeffLag, a.GrainARCoeffShift, a.GrainScaleShift = g.scalingShift, g.arCoeffLag, int(g.arCoeffShift), g.grainScaleShift
	a.GrainChromaFromLuma, a.GrainOverlap, a.GrainClipToRestrictedRange = g.chromaScalingFromLuma != 0, g.overlapFlag != 0, g.clipToRestrictedRange != 0
	a.GrainNumY, a.GrainNumCb, a.GrainNumCr = g.numYPoints, g.numUvPoints[0], g.numUvPoints[1]
	a.GrainY, a.GrainCb, a.GrainCr, a.GrainARY = g.yPoints, g.uvPoints[0], g.uvPoints[1], g.arCoeffsY
	a.GrainCbMult, a.GrainCbLumaMult, a.GrainCbOffset = g.uvMult[0]+128, g.uvLumaMult[0]+128, g.uvOffset[0]+256
	a.GrainCrMult, a.GrainCrLumaMult, a.GrainCrOffset = g.uvMult[1]+128, g.uvLumaMult[1]+128, g.uvOffset[1]+256

	copy(a.GrainARCb[:], g.arCoeffsUv[0][:])
	copy(a.GrainARCr[:], g.arCoeffsUv[1][:])

	return a
}
