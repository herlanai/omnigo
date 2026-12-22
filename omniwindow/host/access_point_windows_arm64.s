#include "textflag.h"

// ARM64 passes doubles independently of the integer argument registers.
TEXT ·uiaPointAddress(SB),NOSPLIT,$0-8
	MOVD $uiaPointThunk<>(SB), R0
	MOVD R0, ret+0(FP)
	RET

TEXT uiaPointThunk<>(SB),NOSPLIT|NOFRAME,$0
	MOVD R1, R3
	FMOVD F0, R1
	FMOVD F1, R2
	MOVD ·uiaPointCallback(SB), R16
	JMP (R16)
