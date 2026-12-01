// ing2ofx converts ING (www.ing.nl) CSV exports to OFX files that programs
// like GnuCash can import.
//
// Idea stolen from ing2ofx.py, Copyright 2013,2016 Arie van Dobben
//
// Licensed under the MIT licence; see the file LICENSE.

package main

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Column names of the Dutch ING CSV export; the code refers to columns by
// these names.
const (
	colDate        = "Datum"
	colName        = "Naam / Omschrijving"
	colAccount     = "Rekening"
	colAccountTo   = "Tegenrekening"
	colCode        = "Code"
	colDebitCredit = "Af Bij"
	colAmount      = "Bedrag (EUR)"
	colMemo        = "Mededelingen"
)

var requiredColumns = []string{
	colDate, colName, colAccount, colAccountTo, colCode, colDebitCredit, colAmount, colMemo,
}

// englishColumns maps the column names of the English export to the Dutch ones.
var englishColumns = map[string]string{
	"Date":               colDate,
	"Name / Description": colName,
	"Account":            colAccount,
	"Counterparty":       colAccountTo,
	"Debit/credit":       colDebitCredit,
	"Amount (EUR)":       colAmount,
	"Notifications":      colMemo,
}

// isCreditValue reports whether a "Af Bij" / "Debit/credit" value means
// incoming money ("Bij" in the Dutch export, "Credit" in the English one).
func isCreditValue(s string) bool {
	return s == "Bij" || s == "Credit"
}

// byDirection marks ING codes whose OFX type depends on the "Af Bij" column.
const byDirection = ""

// trnTypes maps ING transaction codes to OFX TRNTYPE values.
var trnTypes = map[string]string{
	"GT": "PAYMENT",
	"BA": "POS",
	"GM": "ATM",
	"DV": byDirection,
	"OV": byDirection,
	"VZ": byDirection,
	"IC": "DIRECTDEBIT",
	"ST": "DIRECTDEP",
}

// memoTime finds a hh:mm time in the memo; it becomes part of the FITID.
var memoTime = regexp.MustCompile(`\s([0-9]{2}:[0-9]{2})\s`)

// Options control how CSV fields are interpreted.
type Options struct {
	ConvertDate bool // convert dd-mm-yyyy dates to yyyymmdd
}

// Transaction is one CSV row mapped to OFX fields. Text fields are unescaped.
type Transaction struct {
	Account   string
	TrnType   string
	DtPosted  string
	TrnAmt    string
	FitID     string
	Name      string
	AccountTo string
	Memo      string
}

// ReadCSV parses an ING CSV export. Both the comma separated and the
// semicolon separated variants are accepted.
func ReadCSV(r io.Reader, opts Options) ([]Transaction, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) // UTF-8 byte order mark

	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = detectDelimiter(data)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	header, err := reader.Read()
	if err == io.EOF {
		return nil, fmt.Errorf("the file is empty")
	}
	if err != nil {
		return nil, err
	}
	columns := make(map[string]int, len(header))
	for i, name := range header {
		name = strings.TrimSpace(name)
		if dutch, ok := englishColumns[name]; ok {
			name = dutch
		}
		columns[name] = i
	}
	for _, name := range requiredColumns {
		if _, ok := columns[name]; !ok {
			return nil, fmt.Errorf("column %q not found in the header", name)
		}
	}

	var transactions []Transaction
	usedIDs := make(map[string]bool)
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		field := func(name string) string {
			if i := columns[name]; i < len(record) {
				return record[i]
			}
			return ""
		}
		line, _ := reader.FieldPos(0)

		isCredit := isCreditValue(field(colDebitCredit))

		trnType, known := trnTypes[field(colCode)]
		switch {
		case !known:
			trnType = "OTHER"
		case trnType == byDirection && isCredit:
			trnType = "CREDIT"
		case trnType == byDirection:
			trnType = "DEBIT"
		}

		dtPosted := field(colDate)
		if opts.ConvertDate {
			parts := strings.Split(dtPosted, "-")
			for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
				parts[i], parts[j] = parts[j], parts[i]
			}
			dtPosted = strings.Join(parts, "")
		}
		if !isDate(dtPosted) {
			hint := ""
			if !opts.ConvertDate && strings.Contains(dtPosted, "-") {
				hint = " (use -b to convert dd-mm-yyyy dates)"
			}
			return nil, fmt.Errorf("line %d: date %q is not in yyyymmdd format%s", line, dtPosted, hint)
		}

		trnAmt := normalizeAmount(field(colAmount))
		if !isCredit {
			trnAmt = "-" + trnAmt
		}

		accountTo := field(colAccountTo)
		memo := collapseSpaces(field(colMemo))

		timeOfDay := ""
		if m := memoTime.FindStringSubmatch(memo); m != nil {
			timeOfDay = strings.ReplaceAll(m[1], ":", "")
		}

		// The FITID is composed of the counter account, date, time and
		// amount; a counter is appended when that is not unique.
		fitID := accountTo + dtPosted + timeOfDay + strings.NewReplacer(",", "", "-", "", ".", "").Replace(trnAmt)
		uniqueID := fitID
		for n := 1; usedIDs[uniqueID]; n++ {
			uniqueID = fitID + strconv.Itoa(n)
		}
		usedIDs[uniqueID] = true

		transactions = append(transactions, Transaction{
			Account:   strings.ReplaceAll(field(colAccount), " ", ""),
			TrnType:   trnType,
			DtPosted:  dtPosted,
			TrnAmt:    trnAmt,
			FitID:     uniqueID,
			Name:      collapseSpaces(field(colName)),
			AccountTo: accountTo,
			Memo:      memo,
		})
	}
	return transactions, nil
}

// detectDelimiter picks ';' or ',' by counting them in the header line.
func detectDelimiter(data []byte) rune {
	header, _, _ := bytes.Cut(data, []byte("\n"))
	if bytes.Count(header, []byte(";")) > bytes.Count(header, []byte(",")) {
		return ';'
	}
	return ','
}

// normalizeAmount turns a Dutch amount ("1.234,56") into one with a decimal
// point and no thousands separators ("1234.56"). Importers such as GnuCash
// read a comma as a thousands separator, so "100,00" would become 10000. An
// amount without a comma is already in that form and is returned as it is.
func normalizeAmount(s string) string {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, ",") {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, ".", ""), ",", ".")
}

func isDate(s string) bool {
	if len(s) != 8 {
		return false
	}
	_, err := time.Parse("20060102", s)
	return err == nil
}

// collapseSpaces trims a text and reduces runs of spaces to one space. A text
// without double spaces is returned untouched, as the Python original does;
// this keeps the FITIDs equal to the ones it generated.
func collapseSpaces(s string) string {
	for strings.Index(strings.TrimSpace(s), "  ") > 0 {
		s = strings.ReplaceAll(strings.TrimSpace(s), "  ", " ")
	}
	return s
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func escape(s string) string { return escaper.Replace(s) }

const ofxHeader = `
<OFX>
   <SIGNONMSGSRSV1>
      <SONRS>                            <!-- Begin signon -->
         <STATUS>                        <!-- Begin status aggregate -->
            <CODE>0</CODE>               <!-- OK -->
            <SEVERITY>INFO</SEVERITY>
         </STATUS>
         <DTSERVER>%[1]s</DTSERVER>   <!-- Oct. 29, 1999, 10:10:03 am -->
         <LANGUAGE>ENG</LANGUAGE>        <!-- Language used in response -->
         <DTPROFUP>%[1]s</DTPROFUP>   <!-- Last update to profile-->
         <DTACCTUP>%[1]s</DTACCTUP>   <!-- Last account update -->
         <FI>                            <!-- ID of receiving institution -->
            <ORG>NCH</ORG>               <!-- Name of ID owner -->
            <FID>1001</FID>              <!-- Actual ID -->
         </FI>
      </SONRS>                           <!-- End of signon -->
   </SIGNONMSGSRSV1>
   <BANKMSGSRSV1>
      <STMTTRNRS>                        <!-- Begin response -->
         <TRNUID>1001</TRNUID>           <!-- Client ID sent in request -->
         <STATUS>                     <!-- Start status aggregate -->
            <CODE>0</CODE>            <!-- OK -->
            <SEVERITY>INFO</SEVERITY>
         </STATUS>`

const ofxStatementBegin = `
         <STMTRS>                         <!-- Begin statement response -->
            <CURDEF>EUR</CURDEF>
            <BANKACCTFROM>                <!-- Identify the account -->
               <BANKID>121099999</BANKID> <!-- Routing transit or other FI ID -->
               <ACCTID>%s</ACCTID> <!-- Account number -->
               <ACCTTYPE>CHECKING</ACCTTYPE><!-- Account type -->
            </BANKACCTFROM>               <!-- End of account ID -->
            <BANKTRANLIST>                <!-- Begin list of statement trans. -->
               <DTSTART>%s</DTSTART>
               <DTEND>%s</DTEND>`

const ofxTransaction = `
               <STMTTRN>
                  <TRNTYPE>%s</TRNTYPE>
                  <DTPOSTED>%s</DTPOSTED>
                  <TRNAMT>%s</TRNAMT>
                  <FITID>%s</FITID>
                  <NAME>%s</NAME>
                  <BANKACCTTO>
                     <BANKID></BANKID>
                     <ACCTID>%s</ACCTID>
                     <ACCTTYPE>CHECKING</ACCTTYPE>
                  </BANKACCTTO>
                  <MEMO>%s</MEMO>
               </STMTTRN>`

const ofxStatementEnd = `
            </BANKTRANLIST>                   <!-- End list of statement trans. -->
            <LEDGERBAL>                       <!-- Ledger balance aggregate -->
               <BALAMT>0</BALAMT>
               <DTASOF>199910291120</DTASOF><!-- Bal date: 10/29/99, 11:20 am -->
            </LEDGERBAL>                      <!-- End ledger balance -->
         </STMTRS>`

const ofxFooter = `
      </STMTTRNRS>                        <!-- End of transaction -->
   </BANKMSGSRSV1>
</OFX>
      `

// WriteOFX writes the transactions as one OFX document, with one statement
// per account in order of first appearance. now is used for the server date.
func WriteOFX(w io.Writer, transactions []Transaction, now time.Time) error {
	var accounts []string
	seen := make(map[string]bool)
	minDate, maxDate := "", ""
	for _, t := range transactions {
		if !seen[t.Account] {
			seen[t.Account] = true
			accounts = append(accounts, t.Account)
		}
		// yyyymmdd strings order the same way as the dates do.
		if minDate == "" || t.DtPosted < minDate {
			minDate = t.DtPosted
		}
		if t.DtPosted > maxDate {
			maxDate = t.DtPosted
		}
	}

	out := bufio.NewWriter(w)
	fmt.Fprintf(out, ofxHeader, now.Format("20060102"))
	for _, account := range accounts {
		fmt.Fprintf(out, ofxStatementBegin, escape(account), minDate, maxDate)
		for _, t := range transactions {
			if t.Account != account {
				continue
			}
			fmt.Fprintf(out, ofxTransaction, t.TrnType, t.DtPosted, escape(t.TrnAmt),
				escape(t.FitID), escape(t.Name), escape(t.AccountTo), escape(t.Memo))
		}
		out.WriteString(ofxStatementEnd)
	}
	out.WriteString(ofxFooter)
	return out.Flush()
}
