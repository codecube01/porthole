package cli

import "fmt"

const zshHook = `autoload -Uz add-zsh-hook
_porthole_hook() { eval "$(command porthole export zsh)"; }
add-zsh-hook chpwd _porthole_hook
_porthole_hook
`

const bashHook = `_porthole_hook() {
  if [ "$_PORTHOLE_LAST_PWD" != "$PWD" ]; then
    _PORTHOLE_LAST_PWD="$PWD"
    eval "$(command porthole export bash)"
  fi
}
# Join with a newline: the existing value may end in ";" (";;" is a syntax error).
case "$(declare -p PROMPT_COMMAND 2>/dev/null)" in
  "declare -a"*) case " ${PROMPT_COMMAND[*]} " in *_porthole_hook*) ;; *) PROMPT_COMMAND+=(_porthole_hook) ;; esac ;;
  *) case "$PROMPT_COMMAND" in
       *_porthole_hook*) ;;
       *) PROMPT_COMMAND="${PROMPT_COMMAND:+$PROMPT_COMMAND$'\n'}_porthole_hook" ;;
     esac ;;
esac
_porthole_hook
`

// Hook returns the shell snippet to eval in the rc file (zsh|bash).
func Hook(shell string) (string, error) {
	switch shell {
	case "zsh":
		return zshHook, nil
	case "bash":
		return bashHook, nil
	}
	return "", fmt.Errorf("unsupported shell %q (zsh|bash)", shell)
}
