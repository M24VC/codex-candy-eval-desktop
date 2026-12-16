package eval

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"cpa-codex-candy-eval/internal/fingerprint"
)

type Test int

const (
	Candy Test = iota
	Fingerprint
	Pelican
	PelicanCombined
)

type Config struct {
	Base, Key, Model, Effort string
	Test                     Test
	Runs                     int
	Lite                     bool
}

type Bar struct {
	Label, Value string
	Fraction     float64
}

type Result struct {
	Headline, Text, Details, Page  string
	PrimaryMetric, SecondaryMetric string
	Failed                         bool
	ChartTitle                     string
	Bars                           []Bar
}

func Run(ctx context.Context, config Config, report func(string)) (Result, error) {
	auth, err := connect(config.Base, config.Key, config.Lite)
	if err != nil {
		return Result{}, err
	}
	config.Model = strings.TrimSpace(config.Model)
	if !validModelName(config.Model, config.Test != Fingerprint) {
		return Result{}, fmt.Errorf("請填入有效的模型 ID")
	}
	redact := func(text string) string { return strings.ReplaceAll(text, auth.key, "[API Key]") }
	update := func(text string) { report(redact(text)) }
	var result Result
	switch config.Test {
	case Candy:
		result = runCandy(ctx, auth, config, update)
	case Fingerprint:
		result = runFingerprint(ctx, auth, config.Model, update)
	case Pelican, PelicanCombined:
		result, err = runPelican(ctx, auth, config, update)
	default:
		return Result{}, fmt.Errorf("請選擇測試項目")
	}
	result.Text, result.Page = redact(result.Text), redact(result.Page)
	result.Headline, result.Details = redact(result.Headline), redact(result.Details)
	for index := range result.Bars {
		result.Bars[index].Label = redact(result.Bars[index].Label)
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if err != nil {
		err = errors.New(redact(err.Error()))
	}
	return result, err
}

func runCandy(ctx context.Context, auth credential, config Config, report func(string)) Result {
	runs := min(max(config.Runs, 1), 10)
	var results strings.Builder
	var correct, graded, finished int
	for round := 1; round <= runs && ctx.Err() == nil; round++ {
		report(fmt.Sprintf("糖果題 %d / %d", round, runs))
		started := time.Now()
		out, attempts, err := askCodex(ctx, auth, config.Model, config.Effort, "", candyPrompt, answerTimeout, nil)
		if ctx.Err() != nil {
			break
		}
		finished++
		status, answer := "答錯", out.Answer
		switch {
		case err != nil:
			status, answer = "請求失敗", err.Error()
		case hasStandalone21(answer):
			status = "答對"
			correct++
			graded++
		default:
			graded++
		}
		fmt.Fprintf(&results, "第 %d 次 · %s · %s\n%s\n\n", round, status, metrics(started, attempts, out.usage), answer)
	}
	headline := fmt.Sprintf("答對 %d / 有效回答 %d", correct, graded)
	if graded == 0 {
		headline = "未取得有效回答"
	}
	result := Result{Headline: headline, Text: fmt.Sprintf("糖果題 · %s\n答對 %d / 有效回答 %d · 計畫 %d 次", config.Model, correct, graded, runs), Details: results.String(), ChartTitle: "作答分布", SecondaryMetric: fmt.Sprintf("%d / %d", graded, runs), Failed: graded == 0}
	if graded > 0 {
		result.PrimaryMetric = fmt.Sprintf("%.0f%%", 100*float64(correct)/float64(graded))
	}
	if finished > 0 {
		for index, count := range []int{correct, graded - correct, finished - graded} {
			result.Bars = append(result.Bars, Bar{[]string{"答對", "答錯", "請求失敗"}[index], fmt.Sprintf("%d 次", count), float64(count) / float64(finished)})
		}
	}
	return result
}

func runPelican(ctx context.Context, auth credential, config Config, report func(string)) (Result, error) {
	variant := pelicanVariants[int(config.Test-Pelican)]
	report("正在生成鵜鶘圖片…")
	started := time.Now()
	var page string
	out, attempts, err := askCodex(ctx, auth, config.Model, config.Effort, "", variant.Prompt, answerTimeout, func(answer string) (err error) {
		page, err = variant.page(answer)
		return err
	})
	headline := "圖片已生成"
	if err != nil {
		headline = "未取得圖片"
	}
	return Result{Headline: headline, Text: fmt.Sprintf("畫鵜鶘 · %s · %s\n%s", variant.Label, config.Model, metrics(started, attempts, out.usage)), Details: out.Answer, Page: page}, err
}

func runFingerprint(ctx context.Context, auth credential, model string, report func(string)) Result {
	started := time.Now()
	challenges := fingerprint.Challenges()
	type sample struct {
		reply    fingerprint.Reply
		attempts int
		usage    usage
		err      error
	}
	results := make([]sample, len(challenges))
	progress := make(chan struct{}, len(challenges))
	for index, challenge := range challenges {
		go func() {
			result := &results[index]
			var out modelResponse
			out, result.attempts, result.err = askCodex(ctx, auth, model, "", challenge.Instructions, challenge.Prompt, challengeTimeout, func(answer string) error {
				if len(answer) > 64000 {
					result.reply = fingerprint.Reply{}
					return fmt.Errorf("回答過長")
				}
				result.reply = fingerprint.Prepare(answer, challenge.ExpectedCount)
				if !result.reply.Valid() {
					return fmt.Errorf("有效數字不足")
				}
				return nil
			})
			result.usage = out.usage
			progress <- struct{}{}
		}()
	}
	report(fmt.Sprintf("指紋檢測 0 / %d", len(challenges)))
	for done := 1; done <= len(challenges); done++ {
		<-progress
		report(fmt.Sprintf("指紋檢測 %d / %d", done, len(challenges)))
	}
	var replies []fingerprint.Reply
	var total usage
	var attempts int
	var details strings.Builder
	for index, result := range results {
		replies = append(replies, result.reply)
		total.add(result.usage)
		attempts += result.attempts
		fmt.Fprintf(&details, "第 %d 題 · %d 個有效數字 · 嘗試 %d 次\n", index+1, result.reply.Count(), result.attempts)
		if result.err != nil {
			fmt.Fprintf(&details, "%s\n", result.err)
		}
		if result.reply.Text != "" {
			fmt.Fprintf(&details, "%s\n", result.reply.Text)
		}
		fmt.Fprintln(&details)
	}
	heading := fmt.Sprintf("測試模型  %s\n%s", model, metrics(started, attempts, total))
	attribution := fingerprint.Analyze(replies)
	if attribution == nil {
		return Result{Headline: "未取得有效的數字序列", Text: heading, Details: details.String(), SecondaryMetric: fmt.Sprintf("0 / %d", len(challenges)), Failed: true}
	}
	var summary strings.Builder
	if attribution.Decision == "not_model" {
		return Result{Headline: "無法歸因", Text: "數字序列的變化不像語言模型回答。\n\n" + heading, Details: details.String(), SecondaryMetric: fmt.Sprintf("%d / %d", attribution.Used, len(challenges))}
	}
	fmt.Fprintf(&summary, "最接近模型  %s\n模型家族  %s     有效題數  %d / %d\n", attribution.PredictionName, attribution.FamilyPrediction, attribution.Used, len(challenges))
	verdict := "與測試模型不一致"
	if fingerprintModelID(model) == fingerprintModelID(attribution.Prediction) {
		verdict = "與測試模型一致"
	}
	if attribution.Probability != nil {
		fmt.Fprintf(&summary, "歸因機率  %.1f%%\n", *attribution.Probability*100)
	}
	result := Result{Headline: verdict, Text: summary.String() + "\n" + heading, Details: details.String(), ChartTitle: "候選模型歸因機率", SecondaryMetric: fmt.Sprintf("%d / %d", attribution.Used, len(challenges))}
	if attribution.Probability != nil {
		result.PrimaryMetric = fmt.Sprintf("%.1f%%", *attribution.Probability*100)
	}
	for _, candidate := range attribution.Results[:min(4, len(attribution.Results))] {
		if candidate.Probability != nil {
			result.Bars = append(result.Bars, Bar{candidate.DisplayName, fmt.Sprintf("%.1f%%", *candidate.Probability*100), *candidate.Probability})
		}
	}
	return result
}

func fingerprintModelID(model string) string {
	model = strings.ToLower(strings.TrimSpace(model))
	model = model[strings.LastIndex(model, "/")+1:]
	switch model {
	case "gpt-6.1-sol":
		return "6.1-sol"
	case "deepseek-flash":
		return "deepseek-v4.1-flash-1017"
	}
	return model
}

func metrics(started time.Time, attempts int, tokens usage) string {
	return fmt.Sprintf("%.1f 秒 · %d 次請求 · Token 輸入 %d / 輸出 %d / 推理 %d", time.Since(started).Seconds(), attempts, tokens.InputTokens, tokens.OutputTokens, tokens.ReasoningTokens)
}
