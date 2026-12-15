# Second terminal scene of demo.gif, recorded by ./record.sh after demo.tape:
# Bob works on two tasks at once, each in its own folder of worktrees.
Output worktree.mp4

Set Shell "bash"
Set FontSize 18
Set Width 1100
Set Height 780
Set Padding 24
Set Theme "Catppuccin Mocha"
Set TypingSpeed 45ms

Hide
Type "claude() { :; }; export HOME=$DEMO_ROOT/bob PS1='\[\e[1;35m\]bob\[\e[0m\]:\w$ ' && cd ~/team && clear"
Enter
Show

Type "# Two tasks at once: a worktree of each repo per task"
Enter
Type "rbo worktree add feat-refund"
Sleep 300ms
Enter
Sleep 2.5s

Type "rbo worktree add fix-login -p acme-web"
Sleep 300ms
Enter
Sleep 2.5s

Type "rbo worktree list"
Sleep 300ms
Enter
Sleep 2.5s

Type "cd .worktrees/feat-refund && claude   # one agent per task"
Sleep 300ms
Enter
Sleep 3s
