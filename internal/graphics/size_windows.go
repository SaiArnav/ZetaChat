package graphics

import "os"

// Windows Terminal draws sixel as if a cell were 10 by 20.
func cellSize(*os.File) (int, int) { return 0, 0 }
