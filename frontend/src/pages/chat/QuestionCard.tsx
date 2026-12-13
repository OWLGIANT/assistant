/** Agent 结构化问题卡片:单选/多选/自定义输入/跳过,提交后锁定。 */

import { useState } from 'react'
import type { QuestionAnswer, QuestionState } from '@/types/question'

interface QuestionCardProps {
  question: QuestionState
  /** 提交期间禁用所有控件 */
  disabled: boolean
  onChange: (patch: Pick<QuestionState, 'selectedValues' | 'customText'>) => void
  onSubmit: (answer: QuestionAnswer) => Promise<void>
}

/** 当前答案是否满足最低选择规则;自定义文本可替代“未选任何选项”。 */
function canSubmitAnswer(question: QuestionState): boolean {
  const selectedCount = question.selectedValues.length
  const hasCustom = question.customText.trim().length > 0
  const customCount = hasCustom ? 1 : 0
  const answerCount = selectedCount + customCount
  if (answerCount === 0) return false
  return answerCount >= question.data.min_selections
}

export function QuestionCard({
  question,
  disabled,
  onChange,
  onSubmit,
}: QuestionCardProps) {
  const { data } = question
  const [showCustom, setShowCustom] = useState(() => Boolean(question.customText))
  const locked = ['answered', 'skipped', 'expired'].includes(question.status)
  const submitting = question.status === 'submitting'
  const editable = !locked && !submitting && !disabled
  const showActions = !locked && !submitting
  const selected = new Set(question.selectedValues)
  const canSubmit = canSubmitAnswer(question) && editable

  function toggleOption(value: string) {
    if (!editable) return
    const current = question.selectedValues

    if (data.selection_mode === 'single') {
      onChange({
        selectedValues: selected.has(value) ? [] : [value],
        customText: question.customText,
      })
      return
    }

    const next = selected.has(value)
      ? current.filter((item) => item !== value)
      : [...current, value]
    if (next.length > data.max_selections) return
    onChange({ selectedValues: next, customText: question.customText })
  }

  function updateCustom(customText: string) {
    onChange({ selectedValues: question.selectedValues, customText })
  }

  async function handleSubmit(skipped: boolean) {
    if (!editable || (!skipped && !canSubmitAnswer(question))) return
    await onSubmit({
      selected_values: skipped ? [] : question.selectedValues,
      custom_text: skipped ? '' : question.customText.trim(),
      skipped,
    })
  }

  const showInput = data.allow_custom && (showCustom || data.selection_mode === 'none')

  return (
    <div className="as-question">
      <div className="as-question-head">
        <div className="as-question-title">{data.title}</div>
        {data.description && <div className="as-question-desc">{data.description}</div>}
      </div>

      {data.options.length > 0 && (
        <div className="as-question-options">
          {data.options.map((option, index) => {
            const checked = selected.has(option.value)
            return (
              <button
                type="button"
                key={option.value}
                className={`as-question-option${checked ? ' is-selected' : ''}`}
                onClick={() => toggleOption(option.value)}
                disabled={!editable}
                aria-pressed={checked}
              >
                <span className={`as-question-mark is-${data.selection_mode}`}>
                  {data.selection_mode === 'multiple'
                    ? checked ? '✓' : ''
                    : index + 1}
                </span>
                <span className="as-question-option-text">
                  <span className="as-question-option-label">{option.label}</span>
                  {option.description && (
                    <span className="as-question-option-desc">{option.description}</span>
                  )}
                </span>
              </button>
            )
          })}
        </div>
      )}

      {data.allow_custom && data.selection_mode !== 'none' && (
        <button
          type="button"
          className={`as-question-other${showInput ? ' is-selected' : ''}`}
          onClick={() => editable && setShowCustom((value) => !value)}
          disabled={!editable}
        >
          <span className="as-question-mark">✎</span>
          <span>其他</span>
          {!showInput && <span className="as-question-other-hint">请输入</span>}
        </button>
      )}

      {showInput && (
        <div className="as-question-input-wrap">
          <textarea
            className="as-question-input"
            value={question.customText}
            maxLength={data.max_custom_length}
            onChange={(event) => updateCustom(event.target.value)}
            disabled={!editable}
            placeholder="请输入你的回答"
            rows={Math.min(5, Math.max(2, question.customText.split('\n').length))}
          />
          <span className="as-question-count">
            {question.customText.length}/{data.max_custom_length}
          </span>
        </div>
      )}

      {question.error && <div className="as-question-error">{question.error}</div>}

      {locked ? (
        <div className="as-question-result">
          {question.status === 'skipped'
            ? '已跳过'
            : question.status === 'expired'
              ? '问题已过期，请重新发起对话'
              : `已提交：${answerSummary(question)}`}
        </div>
      ) : showActions ? (
        <div className="as-question-actions">
          {data.allow_skip && (
            <button
              type="button"
              className="as-question-skip"
              onClick={() => void handleSubmit(true)}
              disabled={!editable}
            >
              跳过
            </button>
          )}
          <button
            type="button"
            className="as-question-submit"
            onClick={() => void handleSubmit(false)}
            disabled={!canSubmit}
          >
            提交
          </button>
        </div>
      ) : null}
    </div>
  )
}

function answerSummary(question: QuestionState): string {
  const values = question.submittedAnswer?.selected_values ?? question.selectedValues
  const labels = values
    .map((value) => question.data.options.find((option) => option.value === value)?.label)
    .filter((label): label is string => Boolean(label))
  const custom = question.submittedAnswer?.custom_text ?? question.customText.trim()
  if (custom) labels.push(custom)
  return labels.join('、') || '已提交'
}
