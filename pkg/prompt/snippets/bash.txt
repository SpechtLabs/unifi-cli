# Add to ~/.bashrc
# Prefixes the prompt with the current unifi-cli context.

unifi_prompt_info() {
  local segment
  segment="$(unifi prompt 2>/dev/null)" || return
  [ -n "$segment" ] && printf '\001\033[34m\002(unifi:%s)\001\033[0m\002 ' "$segment"
}

PS1='$(unifi_prompt_info)'"$PS1"
