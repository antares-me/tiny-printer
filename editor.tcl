namespace eval editor {
 variable family Go
 variable direction Поперёк
 variable names {bold italic underline strike center right}
 variable saved {}
 variable whole {}
 variable w .left.input
 variable bar .left.format
 variable tools .left.type
 variable fonts [lsort -dictionary -unique [font families]]
 ttk::frame $bar
 ttk::frame $tools
 ttk::combobox $tools.font -width 15 -state readonly -textvariable ::editor::family -values [concat [list Go {Go Mono}] $fonts]
 ttk::combobox $tools.direction -width 10 -state readonly -textvariable ::editor::direction -values {Поперёк Вдоль}
 ttk::label $tools.tape -text "Лента"
 pack $tools.font -side left -fill x -expand 1
 pack $tools.direction $tools.tape -side right -padx 4
 bind $tools.font <<ComboboxSelected>> {editor::fonts; schedule}
 bind $tools.direction <<ComboboxSelected>> {schedule}
 foreach {tag label option} {bold Ж -weight italic К -slant underline П -underline strike З -overstrike} {
  set value 1
  if {$tag eq "bold"} {set value bold}
  if {$tag eq "italic"} {set value italic}
  font create icon$tag -family {DejaVu Sans} -size 11 $option $value
  ttk::style configure $tag.TButton -font icon$tag -padding {6 4}
  ttk::style map $tag.TButton -background {selected #ceebe5} -foreground {selected #005448}
  ttk::button $bar.$tag -text $label -width 2 -style $tag.TButton -command [list editor::toggle $tag]
  pack $bar.$tag -side left -padx 1
 }
 ttk::style configure Align.TButton -padding {5 5}
 foreach {key label} {left Слева center Центр right Справа} {
  ttk::button $bar.$key -text $label -width [string length $label] -style Align.TButton -command [list editor::align $key]
  pack $bar.$key -side left -expand 1 -fill x -padx 1
 }
 $w configure -exportselection 0
 bind $w <ButtonRelease-1> {after idle editor::indicators}
 bind $w <KeyRelease> {after idle editor::indicators}
 $w tag configure underline -underline 1
 $w tag configure strike -overstrike 1
 $w tag configure center -justify center
 $w tag configure right -justify right
 foreach {key tag} {b bold i italic u underline} {
  bind $w <Control-$key> [list editor::shortcut $tag]
 }
}
proc editor::indicators {} {
 variable w; variable bar; variable whole
 if {$::mode ne "text"} return
 set point insert
 if {[llength [$w tag ranges sel]]} {set point sel.first}
 if {[$w compare $point == end-1c]} {set point "end-2c"}
 set tags [$w tag names $point]
 foreach tag {bold italic underline strike} {
  $bar.$tag state [expr {$tag in $tags || $tag in $whole ? "selected" : "!selected"}]
 }
}
proc editor::shortcut {tag} {
 if {$::mode eq "text"} {toggle $tag;return -code break}
}
proc editor::fonts {} {
 variable family; variable w
 set face $family
 if {$face eq "Go"} {set face "DejaVu Sans"}
 if {$face eq "Go Mono"} {set face "DejaVu Sans Mono"}
 $w configure -font [list $face 11]
 $w tag configure bold -font [list $face 11 bold]
 $w tag configure italic -font [list $face 11 italic]
 $w tag configure combined -font [list $face 11 bold italic]
 $w tag raise combined
 $w tag raise sel
}

proc editor::ranges {} {
 variable saved
 if {$::mode ne "text"} {return $saved}
 return [capture]
}
proc editor::capture {} {
 variable w; variable names
 set ranges {}
 foreach tag $names {
  set pairs [$w tag ranges $tag]
  if {[llength $pairs]} {dict set ranges $tag $pairs}
 }
 return $ranges
}
proc editor::leave {} {
 variable w; variable saved; variable names
 set saved [capture]
 foreach tag [concat $names combined] {$w tag remove $tag 1.0 end}
 $w configure -font body
}
proc editor::enter {} {
 variable w; variable saved
 fonts
 dict for {tag pairs} $saved {
  foreach {a b} $pairs {$w tag add $tag $a $b}
 }
 decorate
}
proc editor::decorate {} {
 variable w; variable whole
 foreach tag $whole {$w tag add $tag 1.0 end-1c}
 indicators
 # Tk chooses one font tag per character, so intersections need their own face.
 $w tag remove combined 1.0 end
 foreach {a b} [$w tag ranges bold] {
  set pos $a
  if {"italic" in [$w tag names $a]} {
   set stop [lindex [$w tag prevrange italic "$a +1c"] 1]
   if {[$w compare $stop > $b]} {set stop $b}
   $w tag add combined $a $stop
   set pos $stop
  }
  while {[llength [set pair [$w tag nextrange italic $pos $b]]]} {
   lassign $pair start stop
   if {[$w compare $stop > $b]} {set stop $b}
   $w tag add combined $start $stop
   set pos $stop
  }
 }
}
proc editor::toggle {tag} {
 variable w; variable whole
 set index [lsearch -exact $whole $tag]
 set selected [$w tag ranges sel]
 if {[llength $selected]} {
  lassign $selected a b
  if {[$w compare $b > end-1c]} {set b [$w index end-1c]}
  set remove [expr {$tag in [$w tag names $a]}]
 } else {
  set a 1.0
  set b end-1c
  set remove [expr {$index>=0 || [$w tag ranges $tag] eq [list 1.0 [$w index end-1c]]}]
 }
 if {$index>=0} {set whole [lreplace $whole $index $index]}
 if {$remove} {
  $w tag remove $tag $a $b
 } else {
  $w tag add $tag $a $b
  if {![llength $selected]} {lappend whole $tag}
 }
 decorate
 focus $w
 schedule
}
proc editor::align {tag} {
 variable w; variable whole
 set selected [$w tag ranges sel]
 if {[llength $selected]} {
  lassign $selected a b
  set a [$w index "$a linestart"]
  set b [$w index "$b -1c lineend"]
 } else {set a 1.0;set b end-1c}
 foreach name {center right} {
  $w tag remove $name $a $b
  set index [lsearch -exact $whole $name]
  if {$index>=0} {set whole [lreplace $whole $index $index]}
 }
 if {$tag ne "left"} {
  $w tag add $tag $a $b
  if {![llength $selected]} {lappend whole $tag}
 }
 focus $w
 schedule
}
proc editor::preview {value style} {
 variable family; variable direction; variable w
 decorate
 set path [file join $::dir styles.txt]
 set f [open $path w]
 try {
  dict for {tag pairs} [capture] {
   foreach {a b} $pairs {
    if {[$w compare $b > end-1c]} {set b [$w index end-1c]}
    puts $f [list $tag [$w count -chars 1.0 $a] [$w count -chars 1.0 $b]]
   }
  }
 } finally {close $f}
 set along [expr {$direction eq "Вдоль"}]
 exec $::exe -preview $::png -frame=$style -checklist=$::checklist -size=$::size -font=$family -styles=$path -along=$along -text - << $value
}

namespace eval editor {
 variable divider Отступ
 variable mm 5
 ttk::frame .left.separator
 ttk::combobox .left.separator.kind -width 11 -state readonly -textvariable ::editor::divider \
  -values {Отступ Звёзды Листья Сердца Шестерня Ромбы Лапки {Своё фото…}}
 ttk::spinbox .left.separator.height -width 3 -from 1 -to 100 -textvariable ::editor::mm
 ttk::label .left.separator.unit -text мм
 ttk::button .left.separator.add -text "+ Разделитель" -command editor::insertDivider
 pack .left.separator.kind -side left -fill x -expand 1
 pack .left.separator.height .left.separator.unit .left.separator.add -side left -padx 3
}

proc editor::insertDivider {} {
 variable w; variable divider; variable mm
 if {![regexp {^[1-9][0-9]?$|^100$} $mm]} {
  tk_messageBox -icon warning -message "Укажите высоту разделителя от 1 до 100 мм."
  return
 }
 if {$divider eq "Своё фото…"} {
  set path [tk_getOpenFile -title "Изображение разделителя" -filetypes {{{PNG и JPEG} {.png .jpg .jpeg .PNG .JPG .JPEG}}}]
  if {$path eq ""} {return}
  set marker [format {[[Фото %s мм %s]]} $mm $path]
 } else {
  set marker [format {[[%s %s мм]]} $divider $mm]
 }
 if {[$w compare insert != "insert linestart"]} {set marker "\n$marker"}
 set reuse [expr {[$w compare insert == "insert lineend"] && [$w compare insert < end-1c]}]
 if {!$reuse} {append marker "\n"}
 $w edit separator
 $w insert insert $marker {}
 if {$reuse} {$w mark set insert "insert +1c"}
 $w edit separator
 $w see insert
 focus $w
 schedule
}
