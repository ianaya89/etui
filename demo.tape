# vhs tape for etui demo. Generate with: vhs demo.tape
# Requires a local etcd at 127.0.0.1:2379 seeded with /demo keys.

Output demo.gif

Set Shell "bash"
Set FontSize 15
Set Width 1280
Set Height 720
Set Theme "Catppuccin Mocha"
Set Padding 16
Set TypingSpeed 60ms

Hide
Type "./bin/etui --endpoints 127.0.0.1:2379"
Enter
Sleep 1.5s
Show

# Keys tab: scope to the demo prefix
Type "p"
Sleep 500ms
Type "/demo/"
Sleep 400ms
Enter
Sleep 1.2s

# Tree view
Type "t"
Sleep 1s
Type "lll"
Sleep 800ms
Down@300ms 4
Sleep 800ms

# Back to flat + fuzzy find
Type "t"
Sleep 600ms
Type "/"
Sleep 400ms
Type "flags"
Sleep 1.2s
Enter
Sleep 800ms

# Full-screen value viewer (pretty JSON)
Enter
Sleep 1.5s
Type "/"
Type "regions"
Sleep 1.2s
Enter
Sleep 1.2s
Escape
Sleep 400ms
Escape
Sleep 600ms

# Tour the other tabs
Tab
Sleep 1.3s
Tab
Sleep 1.3s
Tab
Sleep 1.3s
Tab
Sleep 1.8s

Hide
Type "q"
Sleep 500ms
