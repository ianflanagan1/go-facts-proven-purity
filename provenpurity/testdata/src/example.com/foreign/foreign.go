package foreign

func Asm() int // want `Asm: no verdict`

func UsesAsm() int { return Asm() } // want `UsesAsm: fails foreign-code`
