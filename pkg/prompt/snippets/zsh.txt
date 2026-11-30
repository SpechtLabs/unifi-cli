# Add to ~/.zshrc
# Shows the current unifi-cli context in the right prompt.

unifi_prompt_info() {
  local segment
  segment="$(unifi prompt 2>/dev/null)" || return
  [[ -n "$segment" ]] && print -n "%F{33}unifi:${segment}%f"
}

setopt PROMPT_SUBST
RPROMPT='$(unifi_prompt_info)'"${RPROMPT:+ $RPROMPT}"
