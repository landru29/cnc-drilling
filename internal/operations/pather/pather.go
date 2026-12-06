package pather

import (
	"fmt"
	"io"

	"github.com/landru29/cnc-drilling/internal/configuration"
	"github.com/landru29/cnc-drilling/internal/gcode"
	"github.com/landru29/cnc-drilling/internal/geometry"
	"github.com/landru29/cnc-drilling/internal/machine"
	"github.com/landru29/cnc-drilling/internal/shape"
	"github.com/yofu/dxf"
	"github.com/yofu/dxf/entity"
)

// Process is the engraving process.
func Process(in io.Reader, out io.Writer, config configuration.Config, display io.Writer) error {
	drawing, err := dxf.FromReader(in)
	if err != nil {
		return err
	}

	defer func(closer io.Closer) {
		_ = closer.Close()
	}(drawing)

	if _, err := fmt.Fprintf(out, "G90\nG21\nG0 Z%.01f\n", config.SecurityZ); err != nil {
		return err
	}

	if _, err := fmt.Fprintf(out, "%s\n", config.BeforeScript); err != nil {
		return err
	}

	state := machine.NewPath(0, 0, 0)

	arcs := []*entity.Arc{}
	lines := []*entity.Line{}
	lightPolylines := []*entity.LwPolyline{}
	polylines := []*entity.Polyline{}
	circles := []*entity.Circle{}
	splines := []*entity.Spline{}

	var shapeBox *geometry.Box

	for _, geometryElement := range shape.FilterEntities(drawing.Entities(), config.Layers...) {
		if arc, ok := geometryElement.(*entity.Arc); ok {
			arcs = append(arcs, arc)
		}

		if line, ok := geometryElement.(*entity.Line); ok {
			lines = append(lines, line)
		}

		if lightPolyline, ok := geometryElement.(*entity.LwPolyline); ok {
			lightPolylines = append(lightPolylines, lightPolyline)
		}

		if polyline, ok := geometryElement.(*entity.Polyline); ok {
			polylines = append(polylines, polyline)
		}

		if circle, ok := geometryElement.(*entity.Circle); ok {
			circles = append(circles, circle)
		}

		if spline, ok := geometryElement.(*entity.Spline); ok {
			splines = append(splines, spline)
		}

		data := shape.NewLinker("", geometryElement)
		if data == nil {
			continue
		}

		currentBox := data.Box()

		if shapeBox == nil {
			shapeBox = &currentBox

			continue
		}

		currentBox = currentBox.Merge(*shapeBox)
		shapeBox = &currentBox
	}

	tryDeeps := config.TryDeepsZ()
	var box *geometry.Box
	count := 0

	for deepIndex, deep := range tryDeeps {

		for idx, path := range shape.PathsFromDXF(
			shape.WithDXFLines(lines...),
			shape.WithDXFArcs(arcs...),
			shape.WithDXFLwPolyline(lightPolylines...),
			shape.WithDXFPolyline(polylines...),
			shape.WithDXFCircle(circles...),
			shape.WithDXFSpline(splines...),
		) {
			if box == nil {
				box = new(path.Box())
			} else {
				box = new(box.Merge(path.Box()))
			}

			count++

			code, err := gcode.Marshal(
				state,
				path,
				gcode.WithDeep(deep),
				gcode.WithFeed(config.Feed),
				gcode.WithSecurityZ(config.SecurityZ),
				gcode.WithOffset(config.Origin.Computed(shapeBox)),
			)
			if err != nil {
				return err
			}

			if _, err := fmt.Fprintf(
				out,
				";\n;=== Path #%d %d/%d ===\n%s",
				idx,
				deepIndex+1,
				len(tryDeeps),
				string(code),
			); err != nil {
				return err
			}
		}
	}

	if _, err := fmt.Fprintf(out, "%s\n%s\n", config.AfterScript, state.String()); err != nil {
		return err
	}

	if _, err := fmt.Fprintf(display, ";Bounding box: %s\n;Total paths: %d\n", box, count); err != nil {
		return err
	}

	return nil
}
