namespace eval columns {
 variable ratio 1:1
 variable types {Текст QR-код Фото}
 variable kind
 variable path
 ttk::frame .left.columns
 set bar .left.columns.bar
 ttk::frame $bar
 ttk::label $bar.label -text "Колонки и их ширина"
 ttk::combobox $bar.ratio -state readonly -width 7 -values {1:1 1:2 2:1 1:1:1} -textvariable ::columns::ratio
 pack $bar.label $bar.ratio -side left -padx {0 6}
 pack $bar -fill x -pady 4
 bind $bar.ratio <<ComboboxSelected>> {columns::layout; schedule}
 foreach i {0 1 2} initial {QR-код Текст Фото} {
  set kind($i) $initial
  set path($i) ""
  set row .left.columns.c$i
  ttk::frame $row
  ttk::frame $row.head
  ttk::label $row.head.label -width 9
  ttk::combobox $row.head.type -width 8 -state readonly -values $types -textvariable ::columns::kind($i)
  bind $row.head.type <<ComboboxSelected>> {columns::layout; schedule}
  ttk::button $row.head.pick -text "Выбрать…" -command [list columns::choose $i]
  pack $row.head.label $row.head.type -side left -padx {0 6}
  pack $row.head -fill x -pady 3
  text $row.input -font body -width 24 -height 2 -wrap word -undo 1 -padx 6 -pady 4
  bind $row.input <<Modified>> {if {[%W edit modified]} {%W edit modified 0; schedule}}
  ttk::entry $row.file -state readonly -textvariable ::columns::path($i)
 }
}
proc columns::choose {i} {
 variable path
 set file [tk_getOpenFile -title "Фото для колонки" -filetypes {{{PNG и JPEG} {.png .jpg .jpeg .PNG .JPG .JPEG}}}]
 if {$file ne ""} {set path($i) $file; schedule}
}
proc columns::layout {} {
 variable ratio; variable kind
 set labels [expr {$ratio eq "1:1:1" ? {Слева Центр Справа} : {Слева Справа}}]
 foreach i {0 1 2} {
  set row .left.columns.c$i
  pack forget $row $row.head.pick $row.input $row.file
  if {$i >= [llength $labels]} continue
  $row.head.label configure -text [lindex $labels $i]
  if {$kind($i) eq "Фото"} {
   pack $row.head.pick -side left
   pack $row.file -fill x
   pack $row -fill x -pady 3
  } else {
   pack $row.input -fill both -expand 1
   pack $row -fill both -expand 1 -pady 3
  }
 }
}
proc columns::snapshot {} {
 variable ratio; variable kind; variable path
 set data [list $ratio]
 foreach i {0 1 2} {
  lappend data [list $kind($i) [.left.columns.c$i.input get 1.0 end-1c] $path($i)]
 }
 return $data
}
proc columns::restore {data} {
 variable ratio; variable kind; variable path
 set ratio [lindex $data 0]
 foreach i {0 1 2} item [lrange $data 1 end] {
  lassign $item kind($i) value path($i)
  set w .left.columns.c$i.input
  $w delete 1.0 end
  $w insert 1.0 $value
  $w edit reset
 }
}
proc columns::preview {} {
 variable ratio
 set cmd [list $::exe -preview $::png -ratio=$ratio -size=$::size]
 foreach item [lrange [snapshot] 1 [llength [split $ratio :]]] {
  lassign $item kind value path
  switch $kind {
   Фото {lappend cmd -column=image:$path}
   QR-код {lappend cmd -column=qr:$value}
   Текст {lappend cmd -column=text:$value}
  }
 }
 exec {*}$cmd
}
