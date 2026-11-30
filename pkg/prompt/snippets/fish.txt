# Save as ~/.config/fish/functions/fish_right_prompt.fish
# Shows the current unifi-cli context in the right prompt.

function fish_right_prompt
    set -l segment (unifi prompt 2>/dev/null)
    if test -n "$segment"
        set_color blue
        echo -n "unifi:$segment"
        set_color normal
    end
end
