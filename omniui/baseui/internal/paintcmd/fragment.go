package paintcmd

// Fragment is an immutable postfix program. Each pair is an instruction and
// its immediate scalar. The command buffer packs these in its auxiliary stream
// like path vertices, including frame comparison and bounds checks.
type Fragment [][2]float32

const (
	Constant = iota
	X
	Y
	U
	V
	Width
	Height
	Edge
	Add
	Subtract
	Multiply
	Divide
	Minimum
	Maximum
	Sin
	Cos
	Abs
	Sqrt
	Floor
	Fract
	Mix
	Smoothstep
	Clamp
)

const (
	MaxFragmentOps = 96
	FragmentStack  = 12
	MaxScalar      = 1e6
)

// Valid checks every access before a command can reach device memory.
func (code Fragment) Valid() bool {
	if len(code) < 4 || len(code) > MaxFragmentOps {
		return false
	}
	depth := 0
	for _, op := range code {
		if op[0] != float32(int(op[0])) || !(op[1] >= -MaxScalar && op[1] <= MaxScalar) {
			return false
		}
		switch n := int(op[0]); {
		case n < 0 || n > Clamp:
			return false
		case n <= Edge:
			depth++
		case n <= Maximum:
			depth--
		case n >= Mix:
			depth -= 2
		}
		if depth < 1 || depth > FragmentStack {
			return false
		}
	}
	return depth == 4
}
