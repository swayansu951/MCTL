// organise the output format (csv/json/table) using lipgloss

package output

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
)

// table for the arranging the report for more detail

type Table struct {
	Headers   []string
	Rows      [][]string
	Highlight [][2]int
}

// takes the output format to table 't' or json or csv
// gets any typed values
func Printing(w io.Writer, format string, data any, t Table) error {
	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", " ")
		return enc.Encode(data)

	case "csv":
		cw := csv.NewWriter(w)
		//cathc the error
		if err := cw.Write(t.Headers); err != nil {
			return err
		}
		if err := cw.WriteAll(t.Rows); err != nil {
			return err
		}
		return cw.Error()

	case "table":
		return printTable(w, t) // make a function for formating table to return

	default:
		return fmt.Errorf("Unkown formating %q, (valid: 'json/table/csv)", format)
	}

}

func printTable(w io.Writer, t Table) error {
	// design the header and the cells color and looks
	header := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86")).Padding(0, 1)
	cell := lipgloss.NewStyle().Padding(0, 1)

	// create the table
	tbl := table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(lipgloss.NewStyle().
			Foreground(lipgloss.Color("240"))).
		Headers(t.Headers...).
		Rows(t.Rows...).
		StyleFunc(func(row, col int) lipgloss.Style {
			hl := make(map[[2]int]bool, len(t.Highlight))

			for _, h := range t.Highlight {
				hl[h] = true
			}
			if row == table.HeaderRow {
				return header
			}
			if hl[[2]int{row, col}] {
				return cell.Foreground(lipgloss.Color("#16a34a")).Bold(true)
			}

			return cell
		},
		)
	_, err := fmt.Fprintln(w, tbl.Render())
	return err
}
