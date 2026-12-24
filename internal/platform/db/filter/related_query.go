package filter

import (
	"fmt"
	"strings"

	"github.com/alecthomas/participle/v2/lexer"
)

// RelatedEntityQuery returns the part of a filter query that applies to a related entity: the
// conditions on the properties that start with prefix, such as "artifacts.", without the prefix.
//
// It is meant for the entities that match the whole query. The conditions on their own properties
// are left out, and so is an OR that contains one of them, because nothing is then required
// from the related entity.
func RelatedEntityQuery(query, prefix string) (string, error) {
	if strings.TrimSpace(query) == "" {
		return "", nil
	}

	whereClause, err := getParser().ParseString("", query)
	if err != nil {
		return "", fmt.Errorf("error parsing filter query: %w", err)
	}

	return relatedOr(whereClause.Expression.Or, prefix), nil
}

func relatedOr(expr *OrExpression, prefix string) string {
	conditions := []string{}
	for _, and := range append([]*AndExpression{expr.Left}, expr.Right...) {
		condition := relatedAnd(and, prefix)
		if condition == "" {
			return ""
		}
		conditions = append(conditions, condition)
	}
	return strings.Join(conditions, " OR ")
}

func relatedAnd(expr *AndExpression, prefix string) string {
	conditions := []string{}
	for _, term := range append([]*Term{expr.Left}, expr.Right...) {
		if term.Group != nil {
			if condition := relatedOr(term.Group.Or, prefix); condition != "" {
				conditions = append(conditions, "("+condition+")")
			}
			continue
		}

		comparison := joinTokens(term.Comparison.Tokens)
		if condition, ok := strings.CutPrefix(comparison, prefix); ok {
			conditions = append(conditions, condition)
		} else if condition, ok := strings.CutPrefix(comparison, "`"+prefix); ok {
			conditions = append(conditions, "`"+condition)
		}
	}
	return strings.Join(conditions, " AND ")
}

// joinTokens returns the text of the tokens, with a space where the query has some or a comment.
func joinTokens(tokens []lexer.Token) string {
	var text strings.Builder
	for i, token := range tokens {
		if i > 0 && token.Pos.Offset > tokens[i-1].Pos.Offset+len(tokens[i-1].Value) {
			text.WriteByte(' ')
		}
		text.WriteString(token.Value)
	}
	return text.String()
}
