#include "textflag.h"

// ElementProviderFromPoint(this, double x, double y, fragment** out).
TEXT ·uiaPointAddress(SB),NOSPLIT,$0-8
	MOVQ $uiaPointThunk<>(SB), AX
	MOVQ AX, ret+0(FP)
	RET

TEXT uiaPointThunk<>(SB),NOSPLIT|NOFRAME,$0
	MOVQ X1, DX
	MOVQ X2, R8
	MOVQ ·uiaPointCallback(SB), AX
	JMP AX
