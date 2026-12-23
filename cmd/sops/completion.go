package main

import "fmt"

// https://github.com/urfave/cli/blob/v1-maint/autocomplete/zsh_autocomplete
var Zshcompletion = `#compdef %[1]s

_cli_zsh_autocomplete() {

  local -a opts
  local cur prev
  cur=${words[-1]}
  prev=${words[-2]}
  if [[ "$cur" == "-"* ]]; then
    opts=("${(@f)$(_CLI_ZSH_AUTOCOMPLETE_HACK=1 ${words[@]:0:#words[@]-1} ${cur} --generate-bash-completion)}")
  elif [[ "$prev" != "-"* ]]; then
    # urfave/cli takes a word starting with "-" right before
    # --generate-bash-completion for a flag being typed and prints flag names,
    # so after a flag go straight to file names.
    opts=("${(@f)$(_CLI_ZSH_AUTOCOMPLETE_HACK=1 ${words[@]:0:#words[@]-1} --generate-bash-completion)}")
  else
    opts=()
  fi

  if [[ "${opts[1]}" != "" ]]; then
    _describe 'values' opts
  else
    _files
  fi

  return
}

compdef _cli_zsh_autocomplete %[1]s

# When autoloaded from $fpath, zsh runs this file as _%[1]s on the first
# completion attempt; complete right away instead of only registering.
if [[ "${funcstack[1]}" == "_%[1]s" ]]; then
  _cli_zsh_autocomplete
fi
`

// https://github.com/urfave/cli/blob/v1-maint/autocomplete/bash_autocomplete
var Bashcompletion = `#! /bin/bash

_cli_bash_autocomplete() {
  if [[ "${COMP_WORDS[0]}" != "source" ]]; then
    local cur prev opts base
    COMPREPLY=()
    cur="${COMP_WORDS[COMP_CWORD]}"
    prev="${COMP_WORDS[COMP_CWORD-1]}"
    if [[ "$cur" == "-"* ]]; then
      opts=$( ${COMP_WORDS[@]:0:$COMP_CWORD} ${cur} --generate-bash-completion )
    elif [[ "$prev" == "-"* ]]; then
      # urfave/cli takes a word starting with "-" right before
      # --generate-bash-completion for a flag being typed and prints flag names,
      # so after a flag go straight to file names.
      return 0
    else
      opts=$( ${COMP_WORDS[@]:0:$COMP_CWORD} --generate-bash-completion )
    fi
    COMPREPLY=( $(compgen -W "${opts}" -- ${cur}) )
    return 0
  fi
}
complete -o bashdefault -o default -o nospace -F _cli_bash_autocomplete %s
`

func GenBashCompletion(name string) string {
	return fmt.Sprintf(Bashcompletion, name)
}

func GenZshCompletion(name string) string {
	return fmt.Sprintf(Zshcompletion, name)
}
