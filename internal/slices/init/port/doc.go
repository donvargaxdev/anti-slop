// Package port defines where init reads and writes a project; start with project.go.
//
// Its surface is fixed (TestInitPortSurfaceIsFixed): a check adds nothing to it. The fake is in
// porttest, which the in-process driver binds.
package port
