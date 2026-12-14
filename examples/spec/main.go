// Command spec prints the ordered OpenUI LibrarySpec for a model host.
package main

import (
	"fmt"

	"github.com/Aniket-508/openui-mygo"
)

func main() { fmt.Println(string(openui.LibrarySpec())) }
