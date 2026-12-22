Output demo.gif

Require go

Set Shell "bash"
Set FontSize 14
Set Width 740
Set Height 430
Set Padding 10
Set TypingSpeed 75ms
Set Framerate 20

Hide
Type "go build -o gotris ./cmd/gotris && export PATH=$PWD:$PATH PS1='> ' && clear"
Enter
Wait@60s
Show

Type "gotris --seed 42"
Sleep 300ms
Enter
# READY, then the countdown from 3
Sleep 4500ms

Left 3
Space
Sleep 250ms

Space
Sleep 250ms

Right 3
Space
Sleep 900ms

Left 2
Space
Sleep 250ms

Left 2
Space
Sleep 250ms

Right
Space
Sleep 250ms

Space
Sleep 250ms

Right 3
Space
Sleep 250ms

Type "x"
Type "x"
Right 3
Space
Sleep 250ms

Type "x"
Type "x"
Left 2
Space
Sleep 250ms

Right 3
Space
Sleep 250ms

Right
Space
Sleep 250ms

Type "x"
Right 3
Space
Sleep 250ms

Type "x"
Right 4
Space
Sleep 900ms

Type "x"
Left 4
Space
Sleep 900ms

Left
Space
Sleep 250ms

Type "z"
Left 2
Space
Sleep 250ms

Right 2
Space
Sleep 250ms

Left
Space
Sleep 250ms

Type "x"
Right 4
Space
Sleep 900ms

Type "z"
Right 4
Space
Sleep 250ms

Type "x"
Left 4
Space
Sleep 900ms

Space
Sleep 250ms

Type "x"
Left 4
Space
Sleep 900ms

Type "x"
Type "x"
Right 3
Space
Sleep 250ms

Right 3
Space
Sleep 250ms

Left
Space
Sleep 250ms

Type "x"
Right 4
Space
Sleep 900ms

Sleep 1s
Type "Q"
Sleep 3s
