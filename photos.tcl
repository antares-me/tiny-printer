namespace eval album {
 variable pane .left.photos
 variable view $pane.view
 variable listbox $pane.files
 variable ids {}
 variable current ""
 variable serial 0
 variable running 0
 variable jobs {}
 variable resizeTimer ""
 variable width 340
 variable height 250
 variable drag {}
 variable full {0 0 1 1}
 variable s
 variable bounds {}
 variable hint "Добавьте снимки PNG или JPEG"

 ttk::frame $pane
 ttk::frame $pane.tools
 ttk::button $pane.tools.add -text "+ Добавить фото" -command album::add
 ttk::button $pane.tools.up -text "↑" -width 2 -command {album::move -1}
 ttk::button $pane.tools.down -text "↓" -width 2 -command {album::move 1}
 ttk::button $pane.tools.remove -text "Убрать" -command album::remove
 pack $pane.tools.add -side left
 pack $pane.tools.remove $pane.tools.down $pane.tools.up -side right -padx 2
 pack $pane.tools -fill x
 listbox $listbox -exportselection 0 -selectmode browse -height 3 -width 24 -font body -relief flat -selectbackground $::teal -activestyle none
 pack $listbox -fill x -pady 5
 bind $listbox <<ListboxSelect>> {album::selectRow}
 ttk::frame $pane.turn
 foreach {action label} {left {↶ 90°} right {↷ 90°} horizontal {↔} vertical {↕} reset Сброс} {
  ttk::button $pane.turn.$action -width [string length $label] -text $label -command [list album::transform $action]
  pack $pane.turn.$action -side left -fill x -expand 1 -padx 1
 }
 pack $pane.turn -side bottom -fill x -pady {6 0}
 ttk::label $pane.help -textvariable ::album::hint -style Note.TLabel -wraplength 340
 pack $pane.help -side bottom -anchor w -pady {4 0}
 canvas $view -bg #dce3e8 -width 344 -height 260 -highlightthickness 0 -cursor crosshair
 pack $view -fill both -expand 1
 image create photo original
 image create photo strip
 bind $view <Configure> {album::resize %w %h}
 bind $view <ButtonPress-1> {album::begin %x %y}
 bind $view <B1-Motion> {album::motion %x %y}
 bind $view <ButtonRelease-1> {album::finish %x %y}
 bind $view <Button-3> {album::transform full}
}

proc album::add {} {
 set files [tk_getOpenFile -multiple 1 -title "Выберите фотографии" -filetypes {{{Фотографии} {.png .jpg .jpeg .PNG .JPG .JPEG}}}]
 if {[llength $files]} {album::insert $files}
}
proc album::insert {paths} {
 variable ids; variable serial; variable s; variable full
 set first [llength $ids]
 foreach path $paths {
  set id [incr serial]
  lappend ids $id
  set s($id,file) $path
  set s($id,turn) 0
  set s($id,flip) 0
  set s($id,crop) $full
  set s($id,rev) 0
  queue $id
 }
 selectIndex $first
}
proc album::selectIndex {i} {
 variable ids; variable current; variable listbox; variable s
 $listbox delete 0 end
 set n 0
 foreach id $ids {$listbox insert end "[incr n].  [file tail $s($id,file)]"}
 set current [lindex $ids $i]
 if {$current ne ""} {
  $listbox selection set $i
  $listbox see $i
 }
 show
 schedule
}
proc album::selectRow {} {
 variable ids; variable current; variable listbox
 set i [$listbox curselection]
 if {$i eq ""} return
 set current [lindex $ids $i]
 draft::schedule
 show
 scroll
}
proc album::move {delta} {
 variable ids; variable current
 set i [lsearch -exact $ids $current]
 set j [expr {$i+$delta}]
 if {$i<0 || $j<0 || $j>=[llength $ids]} return
 set ids [linsert [lreplace $ids $i $i] $j $current]
 selectIndex $j
}
proc album::remove {} {
 variable ids; variable current; variable s
 set i [lsearch -exact $ids $current]
 if {$i<0} return
 set ids [lreplace $ids $i $i]
 array unset s "$current,*"
 file delete [thumb $current] [part $current] [file join $::dir "fit-$current.png"]
 selectIndex [expr {min($i,[llength $ids]-1)}]
}
proc album::thumb {id} {return [file join $::dir "thumb-$id.png"]}
proc album::part {id} {return [file join $::dir "part-$id.png"]}

proc album::resize {w h} {
 variable resizeTimer
 after cancel $resizeTimer
 set resizeTimer [after 250 [list album::fit $w $h]]
}
proc album::fit {w h} {
 variable width; variable height; variable current
 set width [expr {min(2048,max(1,$w-12))}]
 set height [expr {min(2048,max(1,$h-12))}]
 if {$current ne ""} {show}
}
proc album::queue {id} {
 variable jobs; variable s
 incr s($id,rev)
 unset -nocomplain s($id,rows)
 set s($id,ready) 0
 set s($id,error) ""
 if {$id ni $jobs} {lappend jobs $id}
 if {$::mode eq "image"} {schedule}
 after idle album::next
}
proc album::next {} {
 variable running; variable jobs; variable ids; variable s; variable width; variable height
 if {$running} return
 while {[llength $jobs]} {
  set id [lindex $jobs 0]
  set jobs [lrange $jobs 1 end]
  if {$id ni $ids} continue
  set rev $s($id,rev)
  unset -nocomplain s($id,dimensions)
  file delete [thumb $id] [part $id]
  set cmd [list $::exe _photo $s($id,file) [thumb $id] [part $id] $s($id,turn) $s($id,flip) {*}$s($id,crop) 1024 1024]
  if {[catch {open [list | {*}$cmd 2>@1] r} ch]} {
   set s($id,error) $ch
   schedule
   continue
  }
  set running 1
  set s($id,error) ""
  fconfigure $ch -blocking 0 -encoding utf-8
  fileevent $ch readable [list album::done $ch $id $rev]
  return
 }
}
proc album::done {ch id rev} {
 variable running; variable s; variable ids; variable current
 if {$id in $ids} {append s($id,error) [read $ch]} else {read $ch}
 if {![eof $ch]} return
 fconfigure $ch -blocking 1
 set failed [catch {close $ch} err]
 set running 0
 if {$id ni $ids} {
  file delete [thumb $id] [part $id]
 } elseif {$rev==$s($id,rev)} {
  if {$failed && $s($id,error) eq ""} {set s($id,error) $err}
  set s($id,ready) [expr {!$failed}]
  if {$::mode eq "image"} {
   if {$id eq $current} {show}
   schedule
  }
 } else {set s($id,error) ""}
 after idle album::next
}

proc album::show {} {
 variable current; variable view; variable bounds; variable s; variable hint; variable drag
 variable width; variable height; variable pane; variable ids
 set drag {}
 set bounds {}
 $view delete all
 set id $current
 set state [expr {$id eq ""?"disabled":"normal"}]
 foreach w [concat [winfo children $pane.turn] [list $pane.tools.remove $pane.tools.up $pane.tools.down]] {$w configure -state $state}
 if {$id eq ""} {
  set hint "Добавьте снимки PNG или JPEG"
  return
 }
 if {!$s($id,ready) && $s($id,error) eq ""} {set hint "Подготовка фото…";return}
 if {![file exists [thumb $id]]} {set hint "Не удалось открыть фото";return}
 set fitted [file join $::dir "fit-$id.png"]
 if {![info exists s($id,dimensions)] || $s($id,dimensions) ne [list $width $height]} {
  file delete $fitted
  if {[catch {exec $::exe _fit [thumb $id] $fitted $width $height} err]} {
   set hint $err
   return
  }
  set s($id,dimensions) [list $width $height]
 }
 original read $fitted -format png -shrink
 set w [image width original]
 set h [image height original]
 set x [expr {([winfo width $view]-$w)/2}]
 set y [expr {([winfo height $view]-$h)/2}]
 set bounds [list $x $y $w $h]
 $view create image $x $y -anchor nw -image original
 set hint "Выделите область мышью. Правая кнопка — всё фото."
 outline $s($id,crop)
}
proc album::outline {area} {
 variable bounds; variable view
 $view delete selection
 if {![llength $bounds]} return
 lassign $bounds x y w h
 lassign $area l t r b
 set x1 [expr {$x+$w*$l}];set x2 [expr {$x+$w*$r}]
 set y1 [expr {$y+$h*$t}];set y2 [expr {$y+$h*$b}]
 foreach box [list [list $x $y $x2 $y1] [list $x2 $y [expr {$x+$w}] $y2] [list $x1 $y2 [expr {$x+$w}] [expr {$y+$h}]] [list $x $y1 $x1 [expr {$y+$h}]]] {
  $view create rectangle {*}$box -fill black -stipple gray50 -outline {} -tags selection
 }
 $view create rectangle $x1 $y1 $x2 $y2 -outline white -width 3 -tags selection
 $view create rectangle $x1 $y1 $x2 $y2 -outline $::teal -width 2 -dash {5 3} -tags selection
}
proc album::point {x y} {
 variable bounds
 lassign $bounds ox oy w h
 return [list [expr {min(1.0,max(0.0,($x-$ox)/double($w)))}] [expr {min(1.0,max(0.0,($y-$oy)/double($h)))}]]
}
proc album::begin {x y} {
 variable bounds; variable drag
 if {[llength $bounds]} {set drag [point $x $y]}
}
proc album::motion {x y} {
 variable drag
 if {![llength $drag]} return
 lassign $drag a b
 lassign [point $x $y] c d
 set area [list [expr {min($a,$c)}] [expr {min($b,$d)}] [expr {max($a,$c)}] [expr {max($b,$d)}]]
 outline $area
 return $area
}
proc album::finish {x y} {
 variable current; variable drag; variable s; variable bounds
 if {![llength $drag]} return
 set area [motion $x $y]
 set drag {}
 lassign $area l t r b
 lassign $bounds ox oy w h
 if {($r-$l)*$w<2 || ($b-$t)*$h<2} {outline $s($current,crop);return}
 set s($current,crop) $area
 queue $current
}
proc album::transform {what} {
 variable current; variable s; variable full
 set id $current
 if {$id eq ""} return
 lassign $s($id,crop) l t r b
 set q $s($id,turn)
 set m $s($id,flip)
 switch $what {
  left {
   set q [expr {$q+($m?1:-1)}]
   set area [list $t [expr {1-$r}] $b [expr {1-$l}]]
  }
  right {
   set q [expr {$q+($m?-1:1)}]
   set area [list [expr {1-$b}] $l [expr {1-$t}] $r]
  }
  horizontal {
   set m [expr {!$m}]
   set area [list [expr {1-$r}] $t [expr {1-$l}] $b]
  }
  vertical {
   incr q 2
   set m [expr {!$m}]
   set area [list $l [expr {1-$b}] $r [expr {1-$t}]]
  }
  full {set area $full}
  reset {set area $full;set q 0;set m 0}
 }
 set s($id,crop) $area
 set s($id,turn) [expr {$q%4}]
 set s($id,flip) $m
 queue $id
 show
}

proc album::scroll {} {
 variable current; variable s; variable total
 if {$::valid && [info exists s($current,y)]} {
  .right.view yview moveto [expr {double($s($current,y))/($total+32)}]
 }
}
proc album::compose {} {
 variable ids; variable s; variable total
 set total 0
 foreach id $ids {
  if {$s($id,error) ne ""} {error "[file tail $s($id,file)] — [string trim $s($id,error)]"}
  if {!$s($id,ready)} {error "Подготовка фотографий…"}
 }
 foreach id $ids {
  if {$total} {incr total 16}
  set s($id,y) $total
  if {![info exists s($id,rows)]} {
   strip read [part $id] -format png -shrink
   set s($id,rows) [image height strip]
  }
  incr total $s($id,rows)
  if {$total>12000} {error "Лента длиннее 12 000 точек. Уберите часть снимков."}
 }
 set total [expr {max(90,$total)}]
 paper configure -width 384 -height $total
 paper put white -to 0 0 384 $total
 foreach id $ids {
  strip read [part $id] -format png -shrink
  paper copy strip -to 0 $s($id,y)
 }
 paper write $::png -format png
}
