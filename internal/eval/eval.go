package eval

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cpa-codex-candy-eval/internal/fingerprint"
	"cpa-codex-candy-eval/internal/locale"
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
	Label, Value locale.Text
	Fraction     float64
}

type Result struct {
	Headline, Text, Details        locale.Text
	Page                           string
	PrimaryMetric, SecondaryMetric string
	Failed                         bool
	ChartTitle                     locale.Text
	Bars                           []Bar
}

func Run(ctx context.Context, config Config, report func(locale.Text)) (Result, error) {
	auth, err := connect(config.Base, config.Key, config.Lite)
	if err != nil {
		return Result{}, err
	}
	config.Model = strings.TrimSpace(config.Model)
	if !validModelName(config.Model, config.Test != Fingerprint) {
		return Result{}, locale.Text{"Enter a valid model ID.", "請填入有效的模型 ID", "请输入有效的模型 ID"}
	}
	redact := func(text locale.Text) locale.Text { return text.Replace(auth.key, "[API Key]") }
	update := func(text locale.Text) { report(redact(text)) }
	var result Result
	switch config.Test {
	case Candy:
		result = runCandy(ctx, auth, config, update)
	case Fingerprint:
		result = runFingerprint(ctx, auth, config.Model, update)
	case Pelican, PelicanCombined:
		result, err = runPelican(ctx, auth, config, update)
	default:
		return Result{}, locale.Text{"Select an evaluation.", "請選擇測試項目", "请选择测试项目"}
	}
	result.Text, result.Page = redact(result.Text), strings.ReplaceAll(result.Page, auth.key, "[API Key]")
	result.Headline, result.Details = redact(result.Headline), redact(result.Details)
	for index := range result.Bars {
		result.Bars[index].Label = redact(result.Bars[index].Label)
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if err != nil {
		err = redact(locale.ErrorText(err))
	}
	return result, err
}

func runCandy(ctx context.Context, auth credential, config Config, report func(locale.Text)) Result {
	runs := min(max(config.Runs, 1), 10)
	var results locale.Builder
	correctLabel := locale.Text{"Correct", "答對", "答对"}
	wrongLabel := locale.Text{"Incorrect", "答錯", "答错"}
	failedLabel := locale.Text{"Request failed", "請求失敗", "请求失败"}
	var correct, graded, finished int
	for round := 1; round <= runs && ctx.Err() == nil; round++ {
		report(locale.Format(locale.Text{"Candy benchmark %d / %d", "糖果題 %d / %d", "糖果题 %d / %d"}, round, runs))
		started := time.Now()
		out, attempts, err := askCodex(ctx, auth, config.Model, config.Effort, "", candyPrompt, answerTimeout, nil)
		if ctx.Err() != nil {
			break
		}
		finished++
		status, answer := wrongLabel, locale.Plain(out.Answer)
		switch {
		case err != nil:
			status, answer = failedLabel, locale.ErrorText(err)
		case hasStandalone21(out.Answer):
			status = correctLabel
			correct++
			graded++
		default:
			graded++
		}
		results.Write(locale.Format(locale.Text{"Round %d · %s · %s\n%s\n\n", "第 %d 次 · %s · %s\n%s\n\n", "第 %d 次 · %s · %s\n%s\n\n"}, round, status, metrics(started, attempts, out.usage), answer))
	}
	countSummary := locale.Format(locale.Text{"%d correct / %d valid", "答對 %d / 有效回答 %d", "答对 %d / 有效回答 %d"}, correct, graded)
	headline := countSummary
	if graded == 0 {
		headline = locale.Text{"No valid answers", "未取得有效回答", "未取得有效回答"}
	}
	result := Result{
		Headline: headline,
		Text:     locale.Format(locale.Text{"Candy benchmark · %s\n%s · %d planned", "糖果題 · %s\n%s · 計畫 %d 次", "糖果题 · %s\n%s · 计划 %d 次"}, config.Model, countSummary, runs),
		Details:  results.Text(), ChartTitle: locale.Text{"Answer breakdown", "作答分布", "答题分布"},
		SecondaryMetric: fmt.Sprintf("%d / %d", graded, runs), Failed: graded == 0,
	}
	if graded > 0 {
		result.PrimaryMetric = fmt.Sprintf("%.0f%%", 100*float64(correct)/float64(graded))
	}
	if finished > 0 {
		labels := []locale.Text{correctLabel, wrongLabel, failedLabel}
		for index, count := range []int{correct, graded - correct, finished - graded} {
			result.Bars = append(result.Bars, Bar{labels[index], locale.Format(locale.Text{"%d", "%d 次", "%d 次"}, count), float64(count) / float64(finished)})
		}
	}
	return result
}

func runPelican(ctx context.Context, auth credential, config Config, report func(locale.Text)) (Result, error) {
	variant := pelicanVariants[int(config.Test-Pelican)]
	report(locale.Text{"Generating pelican artwork…", "正在生成鵜鶘圖片…", "正在生成鹈鹕图片…"})
	started := time.Now()
	var page string
	out, attempts, err := askCodex(ctx, auth, config.Model, config.Effort, "", variant.Prompt, answerTimeout, func(answer string) (err error) {
		page, err = variant.page(answer)
		return err
	})
	headline := locale.Text{"Artwork generated", "圖片已生成", "图片已生成"}
	if err != nil {
		headline = locale.Text{"No artwork returned", "未取得圖片", "未取得图片"}
	}
	return Result{Headline: headline, Text: locale.Format(locale.Text{"Draw a pelican · %s · %s\n%s", "畫鵜鶘 · %s · %s\n%s", "画鹈鹕 · %s · %s\n%s"}, variant.Label, config.Model, metrics(started, attempts, out.usage)), Details: locale.Plain(out.Answer), Page: page}, err
}

func runFingerprint(ctx context.Context, auth credential, model string, report func(locale.Text)) Result {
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
					return locale.Text{"The response was too long.", "回答過長", "回答过长"}
				}
				result.reply = fingerprint.Prepare(answer, challenge.ExpectedCount)
				if !result.reply.Valid() {
					return locale.Text{"Too few valid numbers.", "有效數字不足", "有效数字不足"}
				}
				return nil
			})
			result.usage = out.usage
			progress <- struct{}{}
		}()
	}
	progressTemplate := locale.Text{"Fingerprint detection %d / %d", "指紋檢測 %d / %d", "指纹检测 %d / %d"}
	report(locale.Format(progressTemplate, 0, len(challenges)))
	for done := 1; done <= len(challenges); done++ {
		<-progress
		report(locale.Format(progressTemplate, done, len(challenges)))
	}
	var replies []fingerprint.Reply
	var total usage
	var attempts int
	var details locale.Builder
	for index, result := range results {
		replies = append(replies, result.reply)
		total.add(result.usage)
		attempts += result.attempts
		details.Write(locale.Format(locale.Text{"Challenge %d · Valid numbers: %d · Attempts: %d\n", "第 %d 題 · %d 個有效數字 · 嘗試 %d 次\n", "第 %d 题 · %d 个有效数字 · 尝试 %d 次\n"}, index+1, result.reply.Count(), result.attempts))
		if result.err != nil {
			details.Write(locale.Format(locale.Plain("%s\n"), locale.ErrorText(result.err)))
		}
		if result.reply.Text != "" {
			details.Write(locale.Plain(result.reply.Text + "\n"))
		}
		details.Write(locale.Plain("\n"))
	}
	heading := locale.Format(locale.Text{"Test model  %s\n%s", "測試模型  %s\n%s", "测试模型  %s\n%s"}, model, metrics(started, attempts, total))
	attribution := fingerprint.Analyze(replies)
	if attribution == nil {
		return Result{Headline: locale.Text{"No valid number sequences", "未取得有效的數字序列", "未取得有效的数字序列"}, Text: heading, Details: details.Text(), SecondaryMetric: fmt.Sprintf("0 / %d", len(challenges)), Failed: true}
	}
	var summary locale.Builder
	if attribution.Decision == "not_model" {
		return Result{Headline: locale.Text{"Attribution unavailable", "無法歸因", "无法归因"}, Text: locale.Format(locale.Text{"The number patterns are atypical for a language model response.\n\n%s", "數字序列的變化不像語言模型回答。\n\n%s", "数字序列的变化不像语言模型回答。\n\n%s"}, heading), Details: details.Text(), SecondaryMetric: fmt.Sprintf("%d / %d", attribution.Used, len(challenges))}
	}
	summary.Write(locale.Format(locale.Text{"Closest model  %s\nModel family  %s     Valid samples  %d / %d\n", "最接近模型  %s\n模型家族  %s     有效題數  %d / %d\n", "最接近模型  %s\n模型家族  %s     有效题数  %d / %d\n"}, attribution.PredictionName, attribution.FamilyPrediction, attribution.Used, len(challenges)))
	verdict := locale.Text{"Differs from test model", "與測試模型不一致", "与测试模型不一致"}
	if fingerprintMatches(model, attribution.Prediction) {
		verdict = locale.Text{"Matches test model", "與測試模型一致", "与测试模型一致"}
	}
	if attribution.Probability != nil {
		summary.Write(locale.Format(locale.Text{"Attribution probability  %.1f%%\n", "歸因機率  %.1f%%\n", "归因概率  %.1f%%\n"}, *attribution.Probability*100))
	}
	summary.Write(locale.Plain("\n"))
	summary.Write(heading)
	result := Result{Headline: verdict, Text: summary.Text(), Details: details.Text(), ChartTitle: locale.Text{"Candidate attribution probabilities", "候選模型歸因機率", "候选模型归因概率"}, SecondaryMetric: fmt.Sprintf("%d / %d", attribution.Used, len(challenges))}
	if attribution.Probability != nil {
		result.PrimaryMetric = fmt.Sprintf("%.1f%%", *attribution.Probability*100)
	}
	for _, candidate := range attribution.Results[:min(4, len(attribution.Results))] {
		if candidate.Probability != nil {
			result.Bars = append(result.Bars, Bar{locale.Plain(candidate.DisplayName), locale.Plain(fmt.Sprintf("%.1f%%", *candidate.Probability*100)), *candidate.Probability})
		}
	}
	return result
}

func fingerprintModelID(model string) string {
	model = strings.ToLower(strings.TrimSpace(model))
	model = model[strings.LastIndex(model, "/")+1:]
	if model == "gpt-6.1-sol" {
		return "gpt-6-astra"
	}
	return model
}

func fingerprintMatches(model, prediction string) bool {
	modelID, predictionID := fingerprintModelID(model), fingerprintModelID(prediction)
	if modelID == "deepseek-flash" {
		return predictionID == "deepseek-v4.1-flash-1017" || predictionID == "deepseek-v4.1-flash-1214"
	}
	return modelID == predictionID
}

func metrics(started time.Time, attempts int, tokens usage) locale.Text {
	return locale.Format(locale.Text{"%.1fs · Requests: %d · Tokens in %d / out %d / reasoning %d", "%.1f 秒 · %d 次請求 · Token 輸入 %d / 輸出 %d / 推理 %d", "%.1f 秒 · %d 次请求 · Token 输入 %d / 输出 %d / 推理 %d"}, time.Since(started).Seconds(), attempts, tokens.InputTokens, tokens.OutputTokens, tokens.ReasoningTokens)
}
