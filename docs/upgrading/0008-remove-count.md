# Removal of `anti-slop count`

Replace `anti-slop count` calls in scripts with a line and word counter. If you consumed
`count --json`, update the script to read the replacement's output. Choose a counter that
includes a final line without a newline if your inputs need that behavior.
