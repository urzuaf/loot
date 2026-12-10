package preset

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// xmpMeta mirrors the outer Adobe XMP/RDF XML envelope.
// Keeping XML tags in unexported structs isolates the rest of the codebase
// from Adobe's file format details.
type xmpMeta struct {
	RDF xmpRDF `xml:"http://www.w3.org/1999/02/22-rdf-syntax-ns# RDF"`
}

type xmpRDF struct {
	Description *xmpDescription `xml:"http://www.w3.org/1999/02/22-rdf-syntax-ns# Description"`
}

type xmpDescription struct {
	Name               xmpAltText `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ Name"`
	ToneCurve2012      xmpSeqText `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ToneCurvePV2012"`
	ToneCurve2012Red   xmpSeqText `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ToneCurvePV2012Red"`
	ToneCurve2012Green xmpSeqText `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ToneCurvePV2012Green"`
	ToneCurve2012Blue  xmpSeqText `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ToneCurvePV2012Blue"`
	PointColors        xmpSeqText `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ PointColors"`

	WhiteBalance             string   `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ WhiteBalance,attr"`
	Temperature              xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ Temperature,attr"`
	Tint                     xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ Tint,attr"`
	IncrementalTemperature   xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ IncrementalTemperature,attr"`
	IncrementalTint          xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ IncrementalTint,attr"`
	Exposure2012           xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ Exposure2012,attr"`
	Contrast2012           xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ Contrast2012,attr"`
	Highlights2012         xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ Highlights2012,attr"`
	Shadows2012            xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ Shadows2012,attr"`
	Whites2012               xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ Whites2012,attr"`
	Blacks2012               xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ Blacks2012,attr"`
	ParametricShadows        xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ParametricShadows,attr"`
	ParametricDarks          xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ParametricDarks,attr"`
	ParametricLights         xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ParametricLights,attr"`
	ParametricHighlights     xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ParametricHighlights,attr"`
	ParametricShadowSplit    xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ParametricShadowSplit,attr"`
	ParametricMidtoneSplit   xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ParametricMidtoneSplit,attr"`
	ParametricHighlightSplit xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ParametricHighlightSplit,attr"`
	Vibrance               xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ Vibrance,attr"`
	Saturation             xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ Saturation,attr"`
	HueAdjustmentRed       xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ HueAdjustmentRed,attr"`
	HueAdjustmentOrange    xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ HueAdjustmentOrange,attr"`
	HueAdjustmentYellow    xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ HueAdjustmentYellow,attr"`
	HueAdjustmentGreen     xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ HueAdjustmentGreen,attr"`
	HueAdjustmentAqua      xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ HueAdjustmentAqua,attr"`
	HueAdjustmentBlue      xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ HueAdjustmentBlue,attr"`
	HueAdjustmentPurple        xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ HueAdjustmentPurple,attr"`
	HueAdjustmentMagenta       xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ HueAdjustmentMagenta,attr"`
	SaturationAdjustmentRed    xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ SaturationAdjustmentRed,attr"`
	SaturationAdjustmentOrange xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ SaturationAdjustmentOrange,attr"`
	SaturationAdjustmentYellow xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ SaturationAdjustmentYellow,attr"`
	SaturationAdjustmentGreen  xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ SaturationAdjustmentGreen,attr"`
	SaturationAdjustmentAqua   xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ SaturationAdjustmentAqua,attr"`
	SaturationAdjustmentBlue   xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ SaturationAdjustmentBlue,attr"`
	SaturationAdjustmentPurple  xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ SaturationAdjustmentPurple,attr"`
	SaturationAdjustmentMagenta xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ SaturationAdjustmentMagenta,attr"`
	LuminanceAdjustmentRed      xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ LuminanceAdjustmentRed,attr"`
	LuminanceAdjustmentOrange   xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ LuminanceAdjustmentOrange,attr"`
	LuminanceAdjustmentYellow   xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ LuminanceAdjustmentYellow,attr"`
	LuminanceAdjustmentGreen    xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ LuminanceAdjustmentGreen,attr"`
	LuminanceAdjustmentAqua     xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ LuminanceAdjustmentAqua,attr"`
	LuminanceAdjustmentBlue     xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ LuminanceAdjustmentBlue,attr"`
	LuminanceAdjustmentPurple       xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ LuminanceAdjustmentPurple,attr"`
	LuminanceAdjustmentMagenta      xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ LuminanceAdjustmentMagenta,attr"`
	SplitToningShadowHue            xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ SplitToningShadowHue,attr"`
	SplitToningShadowSaturation     xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ SplitToningShadowSaturation,attr"`
	SplitToningHighlightHue         xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ SplitToningHighlightHue,attr"`
	SplitToningHighlightSaturation xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ SplitToningHighlightSaturation,attr"`
	SplitToningBalance             xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ SplitToningBalance,attr"`
	ColorGradeMidtoneHue           xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ColorGradeMidtoneHue,attr"`
	ColorGradeMidtoneSat           xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ColorGradeMidtoneSat,attr"`
	ColorGradeGlobalHue            xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ColorGradeGlobalHue,attr"`
	ColorGradeGlobalSat            xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ColorGradeGlobalSat,attr"`
	ColorGradeShadowLum            xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ColorGradeShadowLum,attr"`
	ColorGradeMidtoneLum           xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ColorGradeMidtoneLum,attr"`
	ColorGradeHighlightLum         xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ColorGradeHighlightLum,attr"`
	ColorGradeGlobalLum            xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ColorGradeGlobalLum,attr"`
	ColorGradeBlending             xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ColorGradeBlending,attr"`
	ShadowTint                     xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ShadowTint,attr"`
	RedHue                         xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ RedHue,attr"`
	RedSaturation                  xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ RedSaturation,attr"`
	GreenHue                       xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ GreenHue,attr"`
	GreenSaturation                xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ GreenSaturation,attr"`
	BlueHue                        xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ BlueHue,attr"`
	BlueSaturation                 xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ BlueSaturation,attr"`
	ConvertToGrayscale             xmpBool  `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ ConvertToGrayscale,attr"`
	GrayMixerRed                   xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ GrayMixerRed,attr"`
	GrayMixerOrange                xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ GrayMixerOrange,attr"`
	GrayMixerYellow                xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ GrayMixerYellow,attr"`
	GrayMixerGreen                 xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ GrayMixerGreen,attr"`
	GrayMixerAqua                  xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ GrayMixerAqua,attr"`
	GrayMixerBlue                  xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ GrayMixerBlue,attr"`
	GrayMixerPurple                xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ GrayMixerPurple,attr"`
	GrayMixerMagenta               xmpFloat `xml:"http://ns.adobe.com/camera-raw-settings/1.0/ GrayMixerMagenta,attr"`
}

type xmpAltText struct {
	Alt xmpRDFList `xml:"http://www.w3.org/1999/02/22-rdf-syntax-ns# Alt"`
}

type xmpSeqText struct {
	Seq xmpRDFList `xml:"http://www.w3.org/1999/02/22-rdf-syntax-ns# Seq"`
}

type xmpRDFList struct {
	Items []string `xml:"http://www.w3.org/1999/02/22-rdf-syntax-ns# li"`
}

func (a xmpAltText) first() string {
	for _, item := range a.Alt.Items {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func parseCurvePoints(items []string) ([]CurvePoint, error) {
	if len(items) == 0 {
		return nil, nil
	}
	points := make([]CurvePoint, 0, len(items))
	for _, item := range items {
		parts := strings.Split(item, ",")
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid curve point %q", item)
		}
		x, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 32)
		if err != nil {
			return nil, fmt.Errorf("invalid curve X in %q: %w", item, err)
		}
		y, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 32)
		if err != nil {
			return nil, fmt.Errorf("invalid curve Y in %q: %w", item, err)
		}
		points = append(points, CurvePoint{
			X: float32(x / 255.0),
			Y: float32(y / 255.0),
		})
	}
	return points, nil
}

func parsePointColors(items []string) ([]PointColor, error) {
	if len(items) == 0 {
		return nil, nil
	}
	var out []PointColor
	for _, item := range items {
		parts := strings.Split(item, ",")
		if len(parts) < 7 {
			return nil, fmt.Errorf("invalid point color entry with %d fields", len(parts))
		}
		vals := make([]float32, 7)
		for i := 0; i < 7; i++ {
			v, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 32)
			if err != nil {
				return nil, fmt.Errorf("invalid point color float %q: %w", parts[i], err)
			}
			vals[i] = float32(v)
		}
		// Lightroom uses -1.000000 as a placeholder for inactive swatches.
		if vals[0] < 0 {
			continue
		}
		if vals[3] == 0 && vals[4] == 0 && vals[5] == 0 {
			continue
		}
		out = append(out, PointColor{
			SrcHue:      vals[0],
			SrcSat:      vals[1],
			SrcLum:      vals[2],
			HueShift:    vals[3],
			SatShift:    vals[4],
			LumShift:    vals[5],
			RangeAmount: vals[6],
		})
	}
	return out, nil
}

// xmpFloat decodes numeric XMP attributes such as "+2.37", "-10", or "".
type xmpFloat float32

func (f *xmpFloat) UnmarshalText(text []byte) error {
	s := strings.TrimSpace(string(text))
	if s == "" {
		*f = 0
		return nil
	}
	v, err := strconv.ParseFloat(s, 32)
	if err != nil {
		return fmt.Errorf("invalid float value %q: %w", s, err)
	}
	*f = xmpFloat(v)
	return nil
}

// xmpBool decodes boolean XMP attributes such as "True", "False", "1", or "".
type xmpBool bool

func (b *xmpBool) UnmarshalText(text []byte) error {
	s := strings.ToLower(strings.TrimSpace(string(text)))
	switch s {
	case "", "false", "0":
		*b = false
	case "true", "1":
		*b = true
	default:
		return fmt.Errorf("invalid bool value %q", s)
	}
	return nil
}

// ParseXMP decodes an Adobe Lightroom .xmp preset from r into a Preset.
func ParseXMP(r io.Reader) (*Preset, error) {
	var meta xmpMeta
	if err := xml.NewDecoder(r).Decode(&meta); err != nil {
		return nil, fmt.Errorf("decoding XMP: %w", err)
	}
	if meta.RDF.Description == nil {
		return nil, fmt.Errorf("decoding XMP: missing rdf:Description element")
	}

	d := meta.RDF.Description
	curve, err := parseCurvePoints(d.ToneCurve2012.Seq.Items)
	if err != nil {
		return nil, fmt.Errorf("decoding XMP tone curve: %w", err)
	}
	curveR, err := parseCurvePoints(d.ToneCurve2012Red.Seq.Items)
	if err != nil {
		return nil, fmt.Errorf("decoding XMP red tone curve: %w", err)
	}
	curveG, err := parseCurvePoints(d.ToneCurve2012Green.Seq.Items)
	if err != nil {
		return nil, fmt.Errorf("decoding XMP green tone curve: %w", err)
	}
	curveB, err := parseCurvePoints(d.ToneCurve2012Blue.Seq.Items)
	if err != nil {
		return nil, fmt.Errorf("decoding XMP blue tone curve: %w", err)
	}
	pointColors, err := parsePointColors(d.PointColors.Seq.Items)
	if err != nil {
		return nil, fmt.Errorf("decoding XMP point colors: %w", err)
	}

	return &Preset{
		Name: d.Name.first(),
		WhiteBalance: WhiteBalance{
			Mode:         strings.TrimSpace(d.WhiteBalance),
			Temperature:  float32(d.IncrementalTemperature),
			Tint:         float32(d.IncrementalTint),
			Kelvin:       float32(d.Temperature),
			AbsoluteTint: float32(d.Tint),
		},
		Tone: Tone{
			Exposure:   float32(d.Exposure2012),
			Contrast:   float32(d.Contrast2012),
			Highlights: float32(d.Highlights2012),
			Shadows:    float32(d.Shadows2012),
			Whites:     float32(d.Whites2012),
			Blacks:     float32(d.Blacks2012),
			Parametric: ParametricCurve{
				Shadows:        float32(d.ParametricShadows),
				Darks:          float32(d.ParametricDarks),
				Lights:         float32(d.ParametricLights),
				Highlights:     float32(d.ParametricHighlights),
				ShadowSplit:    float32(d.ParametricShadowSplit),
				MidtoneSplit:   float32(d.ParametricMidtoneSplit),
				HighlightSplit: float32(d.ParametricHighlightSplit),
			},
			Curve:      curve,
			CurveRed:   curveR,
			CurveGreen: curveG,
			CurveBlue:  curveB,
		},
		Color: Color{
			Vibrance:    float32(d.Vibrance),
			Saturation:  float32(d.Saturation),
			PointColors: pointColors,
			Grayscale:   bool(d.ConvertToGrayscale),
			GrayMixer: HSLChannels{
				Red:     float32(d.GrayMixerRed),
				Orange:  float32(d.GrayMixerOrange),
				Yellow:  float32(d.GrayMixerYellow),
				Green:   float32(d.GrayMixerGreen),
				Aqua:    float32(d.GrayMixerAqua),
				Blue:    float32(d.GrayMixerBlue),
				Purple:  float32(d.GrayMixerPurple),
				Magenta: float32(d.GrayMixerMagenta),
			},
		},
		HSL: HSL{
			Hue: HSLChannels{
				Red:     float32(d.HueAdjustmentRed),
				Orange:  float32(d.HueAdjustmentOrange),
				Yellow:  float32(d.HueAdjustmentYellow),
				Green:   float32(d.HueAdjustmentGreen),
				Aqua:    float32(d.HueAdjustmentAqua),
				Blue:    float32(d.HueAdjustmentBlue),
				Purple:  float32(d.HueAdjustmentPurple),
				Magenta: float32(d.HueAdjustmentMagenta),
			},
			Saturation: HSLChannels{
				Red:     float32(d.SaturationAdjustmentRed),
				Orange:  float32(d.SaturationAdjustmentOrange),
				Yellow:  float32(d.SaturationAdjustmentYellow),
				Green:   float32(d.SaturationAdjustmentGreen),
				Aqua:    float32(d.SaturationAdjustmentAqua),
				Blue:    float32(d.SaturationAdjustmentBlue),
				Purple:  float32(d.SaturationAdjustmentPurple),
				Magenta: float32(d.SaturationAdjustmentMagenta),
			},
			Luminance: HSLChannels{
				Red:     float32(d.LuminanceAdjustmentRed),
				Orange:  float32(d.LuminanceAdjustmentOrange),
				Yellow:  float32(d.LuminanceAdjustmentYellow),
				Green:   float32(d.LuminanceAdjustmentGreen),
				Aqua:    float32(d.LuminanceAdjustmentAqua),
				Blue:    float32(d.LuminanceAdjustmentBlue),
				Purple:  float32(d.LuminanceAdjustmentPurple),
				Magenta: float32(d.LuminanceAdjustmentMagenta),
			},
		},
		ColorGrading: ColorGrading{
			Shadows: ColorWheel{
				Hue:        float32(d.SplitToningShadowHue),
				Saturation: float32(d.SplitToningShadowSaturation),
				Luminance:  float32(d.ColorGradeShadowLum),
			},
			Midtones: ColorWheel{
				Hue:        float32(d.ColorGradeMidtoneHue),
				Saturation: float32(d.ColorGradeMidtoneSat),
				Luminance:  float32(d.ColorGradeMidtoneLum),
			},
			Highlights: ColorWheel{
				Hue:        float32(d.SplitToningHighlightHue),
				Saturation: float32(d.SplitToningHighlightSaturation),
				Luminance:  float32(d.ColorGradeHighlightLum),
			},
			Global: ColorWheel{
				Hue:        float32(d.ColorGradeGlobalHue),
				Saturation: float32(d.ColorGradeGlobalSat),
				Luminance:  float32(d.ColorGradeGlobalLum),
			},
			Balance:  float32(d.SplitToningBalance),
			Blending: float32(d.ColorGradeBlending),
		},
		Calibration: Calibration{
			ShadowTint:      float32(d.ShadowTint),
			RedHue:          float32(d.RedHue),
			RedSaturation:   float32(d.RedSaturation),
			GreenHue:        float32(d.GreenHue),
			GreenSaturation: float32(d.GreenSaturation),
			BlueHue:         float32(d.BlueHue),
			BlueSaturation:  float32(d.BlueSaturation),
		},
	}, nil
}

// LoadXMP reads and parses an Adobe Lightroom .xmp preset file from disk.
func LoadXMP(path string) (*Preset, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening XMP file %s: %w", path, err)
	}
	defer f.Close()

	p, err := ParseXMP(f)
	if err != nil {
		return nil, fmt.Errorf("parsing XMP file %s: %w", path, err)
	}
	return p, nil
}
