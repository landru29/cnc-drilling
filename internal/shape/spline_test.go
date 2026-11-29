package shape_test

import (
	"strings"
	"testing"

	"github.com/landru29/cnc-drilling/internal/gcode"
	"github.com/landru29/cnc-drilling/internal/geometry"
	"github.com/landru29/cnc-drilling/internal/machine"
	"github.com/landru29/cnc-drilling/internal/shape"
	"github.com/stretchr/testify/assert"
	"github.com/yofu/dxf/entity"
)

func TestSplineStartAndEnd(t *testing.T) {
	spline := shape.NewSplineFromArc("spline", &entity.Spline{
		Controls: [][]float64{{1, 2, 0}, {3, 4, 0}},
		Fits:     [][]float64{{5, 6, 0}, {7, 8, 0}},
	})

	assert.Equal(t, geometry.CoordinatesXY{X: 5, Y: 6}, *spline.Start())
	assert.Equal(t, geometry.CoordinatesXY{X: 7, Y: 8}, *spline.End())
}

func TestSplineStartAndEndUseControlPointsWhenNoFitPoints(t *testing.T) {
	spline := shape.NewSplineFromArc("spline", &entity.Spline{
		Controls: [][]float64{{1, 2, 0}, {3, 4, 0}},
	})

	assert.Equal(t, geometry.CoordinatesXY{X: 1, Y: 2}, *spline.Start())
	assert.Equal(t, geometry.CoordinatesXY{X: 3, Y: 4}, *spline.End())
}

func TestSplineBox(t *testing.T) {
	spline := shape.NewSplineFromArc("spline", &entity.Spline{
		Controls: [][]float64{{2, 3, 0}, {-1, 5, 0}, {4, -2, 0}},
		Fits:     [][]float64{{0, 0, 0}, {1, 1, 0}},
	})

	assert.Equal(t, geometry.Box{
		Min: geometry.CoordinatesXY{X: -1, Y: -2},
		Max: geometry.CoordinatesXY{X: 4, Y: 5},
	}, spline.Box())
}

func TestSplineMarshallGCodeFollowsForwardDirection(t *testing.T) {
	spline := shape.NewSplineFromArc("spline", &entity.Spline{
		Fits: [][]float64{{0, 0, 0}, {1, 1, 0}, {2, 0, 0}},
	})
	configs := []gcode.Configurator{
		gcode.WithDeep(1),
		gcode.WithFeed(100),
		gcode.WithSecurityZ(5),
	}

	forward, err := spline.MarshallGCode(machine.NewPath(0, 0, 5), configs...)
	assert.NoError(t, err)
	assert.Contains(t, string(forward), "G0 X0.000 Y0.000")
	assert.Contains(t, string(forward), "G1 X1.000 Y1.000 F100.000")
	assert.True(t, strings.Index(string(forward), "X1.000 Y1.000") < strings.Index(string(forward), "X2.000 Y0.000"))
	assert.Contains(t, string(forward), "G0 Z5.000; Tool up")

	spline.Revert()
	reverse, err := spline.MarshallGCode(machine.NewPath(0, 0, 5), configs...)
	assert.NoError(t, err)
	assert.Contains(t, string(reverse), "G0 X2.000 Y0.000")
	assert.True(t, strings.Index(string(reverse), "X1.000 Y1.000") < strings.Index(string(reverse), "X0.000 Y0.000"))
}

func TestSplineMarshallGCodeSamplesControlSpline(t *testing.T) {
	spline := shape.NewSplineFromArc("spline", &entity.Spline{
		Degree:   2,
		Knots:    []float64{0, 0, 0, 1, 1, 1},
		Controls: [][]float64{{0, 0, 0}, {1, 2, 0}, {2, 0, 0}},
	})

	output, err := spline.MarshallGCode(machine.NewPath(0, 0, 5),
		gcode.WithDeep(1),
		gcode.WithFeed(100),
		gcode.WithSecurityZ(5),
	)
	assert.NoError(t, err)
	assert.Contains(t, string(output), "G0 X0.000 Y0.000")
	assert.Contains(t, string(output), "G1 X1.000 Y1.000 F100.000")
	assert.Contains(t, string(output), "G1 X2.000 Y0.000 F100.000")
}
