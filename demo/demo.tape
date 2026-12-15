# First terminal scene of demo.gif. Run through ./record.sh, which builds rbo
# and the fake home directories, then appends vs-code.png and worktree.tape.
Output terminal.mp4

Set Shell "bash"
Set FontSize 18
Set Width 1100
Set Height 780
Set Padding 24
Set Theme "Catppuccin Mocha"
Set TypingSpeed 45ms

Hide
Type "export HOME=$DEMO_ROOT/alice PS1='\[\e[1;36m\]alice\[\e[0m\]:\w$ ' && cd ~ && clear"
Enter
Show

Type "# Alice indexes her local repos"
Enter
Type "rbo scan"
Sleep 300ms
Enter
Sleep 1.5s

Type "mkdir team && rbo init team -p acme-api -p acme-web"
Sleep 300ms
Enter
Sleep 3s

Type "cat team/repobento.toml   # commit and push this"
Sleep 300ms
Enter
Sleep 4s

Hide
Type "cp -R ~/team $DEMO_ROOT/bob/ && cd $DEMO_ROOT/bob/team && rm -rf CLAUDE.local.md *.code-workspace .claude/settings.local.json"
Enter
Type "code() { :; }; export HOME=$DEMO_ROOT/bob PS1='\[\e[1;35m\]bob\[\e[0m\]:\w$ ' && clear"
Enter
Show

Type "# Bob clones the workspace. His checkouts live elsewhere."
Enter
Type "rbo sync"
Sleep 300ms
Enter
Sleep 3s

Type "code team.code-workspace   # or: claude"
Sleep 300ms
Enter
Sleep 1s
