// Package shader compiles bounded, pure Go expressions into portable pixel
// programs. It never evaluates application code or inserts source into a
// native shader. Compile once outside View. Draw binds scalar uniforms.
package shader

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"strconv"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
)

// Program is immutable after Compile. Concurrent windows may share it.
type Program struct {
	code     paintcmd.Fragment
	bindings []binding
}
type binding struct {
	i    int
	name string
}

// Options supplies per-draw scalar values and a corner radius in DIP.
type Options struct {
	Uniforms map[string]float32
	Radius   float64
}

// Compile accepts vec4(red,green,blue,alpha), with unpremultiplied channels
// in [0,1]. Built-ins are x,y in DIP from the top-left, u,v in [0,1],
// width,height in DIP and signed distance edge. Other names are uniforms.
func Compile(source string) (*Program, error) {
	if len(source) > 4096 {
		return nil, errors.New("shader: expression exceeds 4096 bytes")
	}
	expr, err := parser.ParseExpr(source)
	if err != nil {
		return nil, fmt.Errorf("shader: %w", err)
	}
	call, ok := expr.(*ast.CallExpr)
	if !ok || len(call.Args) != 4 || call.Ellipsis.IsValid() {
		return nil, errors.New("shader: expected vec4(r, g, b, a)")
	}
	fn, ok := call.Fun.(*ast.Ident)
	if !ok || fn.Name != "vec4" {
		return nil, errors.New("shader: expected vec4 result")
	}
	p := new(Program)
	for _, arg := range call.Args {
		if err := p.compile(arg, 0); err != nil {
			return nil, err
		}
	}
	if !p.code.Valid() {
		return nil, errors.New("shader: invalid scalar or expression exceeds stack or instruction budget")
	}
	return p, nil
}

// MustCompile panics on an invalid expression. Use for static constants.
func MustCompile(source string) *Program {
	p, err := Compile(source)
	if err != nil {
		panic(err)
	}
	return p
}

var coordinates = map[string]int{"x": paintcmd.X, "y": paintcmd.Y, "u": paintcmd.U, "v": paintcmd.V, "width": paintcmd.Width, "height": paintcmd.Height, "edge": paintcmd.Edge}
var functions = map[string]struct{ op, arity int }{
	"sin": {paintcmd.Sin, 1}, "cos": {paintcmd.Cos, 1}, "abs": {paintcmd.Abs, 1}, "sqrt": {paintcmd.Sqrt, 1}, "floor": {paintcmd.Floor, 1}, "fract": {paintcmd.Fract, 1},
	"min": {paintcmd.Minimum, 2}, "max": {paintcmd.Maximum, 2},
	"mix": {paintcmd.Mix, 3}, "smoothstep": {paintcmd.Smoothstep, 3}, "clamp": {paintcmd.Clamp, 3},
}

func (p *Program) emit(op int, value float32) {
	p.code = append(p.code, [2]float32{float32(op), value})
}
func (p *Program) compile(expr ast.Expr, depth int) error {
	if depth > 48 || len(p.code) >= paintcmd.MaxFragmentOps {
		return errors.New("shader: expression too complex")
	}
	switch n := expr.(type) {
	case *ast.ParenExpr:
		return p.compile(n.X, depth+1)
	case *ast.BasicLit:
		if n.Kind == token.FLOAT || n.Kind == token.INT {
			v, err := strconv.ParseFloat(n.Value, 32)
			if err == nil {
				p.emit(paintcmd.Constant, float32(v))
				return nil
			}
		}
	case *ast.Ident:
		if op, ok := coordinates[n.Name]; ok {
			p.emit(op, 0)
		} else {
			p.bindings = append(p.bindings, binding{len(p.code), n.Name})
			p.emit(paintcmd.Constant, 0)
		}
		return nil
	case *ast.UnaryExpr:
		if n.Op == token.ADD {
			return p.compile(n.X, depth+1)
		}
		if n.Op == token.SUB {
			if err := p.compile(n.X, depth+1); err != nil {
				return err
			}
			p.emit(paintcmd.Constant, -1)
			p.emit(paintcmd.Multiply, 0)
			return nil
		}
	case *ast.BinaryExpr:
		op := map[token.Token]int{token.ADD: paintcmd.Add, token.SUB: paintcmd.Subtract, token.MUL: paintcmd.Multiply, token.QUO: paintcmd.Divide}[n.Op]
		if op != 0 {
			if err := p.compile(n.X, depth+1); err != nil {
				return err
			}
			if err := p.compile(n.Y, depth+1); err != nil {
				return err
			}
			p.emit(op, 0)
			return nil
		}
	case *ast.CallExpr:
		if id, ok := n.Fun.(*ast.Ident); ok && !n.Ellipsis.IsValid() {
			if fn, ok := functions[id.Name]; ok && len(n.Args) == fn.arity {
				for _, arg := range n.Args {
					if err := p.compile(arg, depth+1); err != nil {
						return err
					}
				}
				p.emit(fn.op, 0)
				return nil
			}
		}
	}
	return fmt.Errorf("shader: unsupported expression at byte %d", expr.Pos())
}

// Draw records a shader command on supported renderers. On a CPU painter or
// a custom backend without program support it shades the same rounded shape
// in Go. Invalid options fail before any pixels or commands change.
func (p *Program) Draw(dst *ui.Painter, r ui.Rect, o Options) error {
	if p == nil || len(p.code) == 0 || dst == nil {
		return errors.New("shader: missing program or painter")
	}
	for _, n := range []float64{r.X, r.Y, r.W, r.H, o.Radius} {
		if !(math.Abs(n) <= paintcmd.MaxScalar) {
			return errors.New("shader: invalid geometry")
		}
	}
	if o.Radius < 0 || r.W < 0 || r.H < 0 {
		return errors.New("shader: negative radius or dimensions")
	}
	if r.W == 0 || r.H == 0 {
		return nil
	}
	code := p.code
	if len(p.bindings) > 0 {
		code = append(paintcmd.Fragment(nil), p.code...)
		for _, b := range p.bindings {
			v, ok := o.Uniforms[b.name]
			if !ok || !(v >= -paintcmd.MaxScalar && v <= paintcmd.MaxScalar) {
				return fmt.Errorf("shader: missing or invalid uniform %q", b.name)
			}
			code[b.i][1] = v
		}
	}
	dst.PaintFragment(r, o.Radius, code)
	return nil
}
