package shape

import (
	"fmt"
	"math"
	"strings"

	"github.com/landru29/cnc-drilling/internal/gcode"
	"github.com/landru29/cnc-drilling/internal/geometry"
	"github.com/landru29/cnc-drilling/internal/machine"
	"github.com/yofu/dxf/entity"
)

// Spline is a spline segment.
type Spline struct {
	Name       string
	startPoint geometry.CoordinatesXY
	endPoint   geometry.CoordinatesXY
	Bounds     geometry.Box
	forward    bool
	points     []geometry.CoordinatesXY
}

// NewSplineFromArc is a builder.
func NewSplineFromArc(name string, data *entity.Spline) *Spline {
	output := &Spline{
		Name:    name,
		forward: true,
	}

	if data == nil {
		return output
	}

	mins, maxs := data.BBox()
	output.Bounds = geometry.Box{
		Min: geometry.CoordinatesXY{
			X: mins[0],
			Y: mins[1],
		},
		Max: geometry.CoordinatesXY{
			X: maxs[0],
			Y: maxs[1],
		},
	}

	if len(data.Fits) > 0 {
		output.points = splineCoordinates(data.Fits)
	} else if points, ok := sampleNURBS(data.Controls, data.Knots, data.Weights, data.Degree); ok {
		output.points = points
	} else {
		output.points = splineCoordinates(data.Controls)
	}

	if len(output.points) > 0 {
		output.startPoint = output.points[0]
		output.endPoint = output.points[len(output.points)-1]
	}

	return output
}

func splineCoordinates(points [][]float64) []geometry.CoordinatesXY {
	output := make([]geometry.CoordinatesXY, 0, len(points))
	for _, point := range points {
		if len(point) < 2 {
			continue
		}

		output = append(output, geometry.CoordinatesXY{X: point[0], Y: point[1]})
	}

	return output
}

func sampleNURBS(controls [][]float64, knots, weights []float64, degree int) ([]geometry.CoordinatesXY, bool) {
	controlCount := len(controls)

	if controlCount == 0 || degree < 1 || degree >= controlCount || len(knots) != controlCount+degree+1 {
		return nil, false
	}

	for _, control := range controls {
		if len(control) < 2 {
			return nil, false
		}
	}

	firstParameter := knots[degree]

	lastParameter := knots[controlCount]

	if lastParameter <= firstParameter {
		return nil, false
	}

	const samplesPerSpan = 16

	output := make([]geometry.CoordinatesXY, 0, (controlCount-degree)*samplesPerSpan+1)

	for idx := degree; idx < controlCount; idx++ {
		start, end := knots[idx], knots[idx+1]

		if end <= start || start < firstParameter || end > lastParameter {
			continue
		}

		for sample := range samplesPerSpan {
			parameter := start + (end-start)*float64(sample)/samplesPerSpan
			point, ok := evaluateNURBS(controls, knots, weights, degree, parameter)

			if !ok {
				return nil, false
			}

			output = append(output, point)
		}
	}

	lastPoint, ok := evaluateNURBS(controls, knots, weights, degree, lastParameter)
	if !ok || len(output) == 0 {
		return nil, false
	}

	return append(output, lastPoint), true
}

func evaluateNURBS(controls [][]float64, knots, weights []float64, degree int, parameter float64) (geometry.CoordinatesXY, bool) {
	lastControl := len(controls) - 1

	span := lastControl

	if parameter < knots[lastControl+1] {
		for idx := degree; idx <= lastControl; idx++ {
			if parameter >= knots[idx] && parameter < knots[idx+1] {
				span = idx
				break
			}
		}
	}

	basis := make([]float64, degree+1)

	left := make([]float64, degree+1)

	right := make([]float64, degree+1)

	basis[0] = 1

	for j := 1; j <= degree; j++ {
		left[j] = parameter - knots[span+1-j]

		right[j] = knots[span+j] - parameter

		saved := 0.0

		for r := 0; r < j; r++ {
			denominator := right[r+1] + left[j-r]

			temp := 0.0

			if denominator != 0 {
				temp = basis[r] / denominator
			}

			basis[r] = saved + right[r+1]*temp

			saved = left[j-r] * temp
		}

		basis[j] = saved
	}

	var x, y, denominator float64

	for idx, value := range basis {
		controlIndex := span - degree + idx

		weight := 1.0

		if controlIndex < len(weights) {
			weight = weights[controlIndex]
		}

		factor := value * weight

		x += factor * controls[controlIndex][0]

		y += factor * controls[controlIndex][1]

		denominator += factor
	}

	if denominator == 0 || math.IsNaN(denominator) {
		return geometry.CoordinatesXY{}, false
	}

	return geometry.CoordinatesXY{
		X: x / denominator,
		Y: y / denominator,
	}, true
}

// Start implements the Linker interface.
func (s Spline) Start() *geometry.CoordinatesXY {
	if !s.forward {
		return &s.endPoint
	}

	return &s.startPoint
}

// End implements the Linker interface.
func (s Spline) End() *geometry.CoordinatesXY {
	if !s.forward {
		return &s.startPoint
	}

	return &s.endPoint
}

// Revert implements the Linker interface.
func (s *Spline) Revert() {
	s.forward = !s.forward
}

// Weight implements the Linker interface.
func (s Spline) Weight(other Linker) [2]float64 {
	return [2]float64{
		s.End().Weight(*other.Start()),
		s.End().Weight(*other.End()),
	}
}

// Box implements the Linker interface.
func (s Spline) Box() geometry.Box {
	return s.Bounds
}

// MarshallGCode implements the Marshaler interface.
func (s Spline) MarshallGCode(state *machine.Path, configs ...gcode.Configurator) ([]byte, error) {
	options := gcode.Options{}
	for _, config := range configs {
		config(&options)
	}

	var output strings.Builder
	fmt.Fprintf(&output, ";------ Spline %s\n", s.Name)

	if len(s.points) == 0 {
		return []byte(output.String()), nil
	}

	start := s.Start()
	if !options.IgnoreStart {
		fmt.Fprintf(
			&output,
			"G0 X%.03f Y%.03f\nG1 Z%.03f F%.03f; Tool down\n",
			start.X-options.OffsetX(),
			start.Y-options.OffsetY(),
			-options.Deep,
			options.Feed,
		)
	}

	if s.forward {
		for _, point := range s.points[1:] {
			fmt.Fprintf(&output, "G1 X%.03f Y%.03f F%.03f\n", point.X-options.OffsetX(), point.Y-options.OffsetY(), options.Feed)
		}
	} else {
		for idx := len(s.points) - 2; idx >= 0; idx-- {
			point := s.points[idx]
			fmt.Fprintf(&output, "G1 X%.03f Y%.03f F%.03f\n", point.X-options.OffsetX(), point.Y-options.OffsetY(), options.Feed)
		}
	}

	if !options.IgnoreEnd {
		fmt.Fprintf(&output, "G0 Z%.03f; Tool up\n", options.SecurityZ)
	}

	return []byte(output.String()), nil
}
