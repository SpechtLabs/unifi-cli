# Add to ~/.config/fish/config.fish
# Defines a function that prints the current unifi-cli context. Call it from
# the prompt function you already have, for example in fish_right_prompt:
#
#     function fish_right_prompt
#         unifi_prompt_segment
#         # ... the rest of your right prompt ...
#     end
#
# If you have no fish_right_prompt yet, the three lines above are all it
# needs.

function unifi_prompt_segment --description "The current unifi-cli context"
    set -l segment (unifi prompt 2>/dev/null)
    if test -n "$segment"
        set_color blue
        echo -n "unifi:$segment "
        set_color normal
    end
end
