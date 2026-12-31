import { useEffect, useRef } from 'react'
import { Check, CornerDownLeft, MessageCircleQuestion } from 'lucide-react'
import { useLanguage } from '@/services/preferences'
import type { QuestionAnswer, QuestionState } from '@/types/question'

interface QuestionCardProps {
  question: QuestionState
  disabled: boolean
  onChange: (patch: Partial<QuestionState>) => void
  onSubmit: (answer: QuestionAnswer) => Promise<void>
}

export function QuestionCard({ question, disabled, onChange, onSubmit }: QuestionCardProps) {
  const t = useLanguage()
  const { data, selectedValues, customText, status } = question
  const root = useRef<HTMLDivElement>(null)
  const multiple = data.selection_mode === 'multiple'
  const textOnly = data.selection_mode === 'none'
  const locked = disabled || status === 'submitting'
  const count = selectedValues.length
  const total = count + Number(Boolean(customText.trim()))
  const valid = total > 0 && total >= data.min_selections && count <= data.max_selections
  useEffect(() => {
    root.current?.focus({ preventScroll: true })
  }, [data.question_id])

  function toggle(value: string) {
    if (locked) return
    const next = selectedValues.includes(value)
      ? selectedValues.filter((item) => item !== value)
      : multiple ? [...selectedValues, value] : [value]
    if (next.length <= data.max_selections) onChange({ selectedValues: next, error: undefined })
  }

  function submit(skip = false) {
    if (locked || (skip ? !data.allow_skip : !valid)) return
    void onSubmit({ selected_values: skip ? [] : selectedValues, custom_text: skip ? '' : customText.trim(), skipped: skip })
  }

  return (
    <div ref={root} className="as-question" role="group" tabIndex={-1} aria-label={data.title}
      onKeyDown={(event) => {
        if (event.nativeEvent.isComposing || event.altKey || event.metaKey || event.ctrlKey) return
        if (event.key === 'Enter' && !event.shiftKey && !(event.target instanceof HTMLButtonElement)) {
          event.preventDefault()
          submit()
        } else if (!(event.target instanceof HTMLTextAreaElement) && /^[1-9]$/.test(event.key)) {
          const option = data.options[Number(event.key) - 1]
          if (option) toggle(option.value)
        }
      }}>
      <div className="as-question-head">
        <div className="as-question-kind">
          <MessageCircleQuestion size={15} />{t('需要你确认', 'Your input is needed')}
          <span>{textOnly ? t('文字回答', 'Text response') : multiple ? t(`多选 · 已选 ${count}/${data.max_selections}`, `Multiple choice · ${count}/${data.max_selections}`) : t('单选', 'Single choice')}</span>
        </div>
        <div className="as-question-title">{data.title}</div>
        {data.description && <div className="as-question-desc">{data.description}</div>}
      </div>
      <div className="as-question-options">
        {data.options.map((option, index) => {
          const checked = selectedValues.includes(option.value)
          return (
            <button type="button" key={option.value} aria-pressed={checked}
              className={`as-question-option${checked ? ' is-selected' : ''}`}
              disabled={locked || (multiple && !checked && count >= data.max_selections)}
              onClick={() => toggle(option.value)}>
              <span aria-hidden className={`as-question-mark is-${data.selection_mode}`}>{checked ? <Check size={14} /> : index + 1}</span>
              <span className="as-question-option-text">
                <span className="as-question-option-label">{option.label}
                  {data.recommended_value === option.value && <small>{t('推荐', 'Recommended')}</small>}
                </span>
                {option.description && <span className="as-question-option-desc">{option.description}</span>}
              </span>
            </button>
          )
        })}
      </div>
      {data.allow_custom && (
        <div className="as-question-input-wrap">
          <textarea className="as-question-input" rows={textOnly ? 2 : 1} aria-label={t('自定义回答', 'Custom response')}
            placeholder={textOnly ? t('输入回答，Enter 提交', 'Enter your answer') : t('也可以直接回答，或补充说明…', 'Type a response or add details…')}
            value={customText} disabled={locked}
            onChange={(e) => onChange({ customText: Array.from(e.target.value).slice(0, data.max_custom_length).join(''), error: undefined })} />
          {customText && <span className="as-question-count">{Array.from(customText).length}/{data.max_custom_length}</span>}
        </div>
      )}
      {question.error && <div role="alert" className="as-question-error">{question.error}</div>}
      <div className="as-question-actions">
        <span>{multiple && data.min_selections > 1 ? t(`至少回答 ${data.min_selections} 项`, `At least ${data.min_selections} answers`) : textOnly ? t('Shift + Enter 换行', 'Shift + Enter for a new line') : t('数字键选择', 'Number keys to select')}</span>
        {data.allow_skip && <button type="button" className="as-question-skip" disabled={locked} onClick={() => submit(true)}>{t('跳过', 'Skip')}</button>}
        <button type="button" className="as-question-submit" disabled={locked || !valid} onClick={() => submit()}>
          {status === 'submitting' ? t('提交中…', 'Submitting…') : status === 'failed' ? t('重新提交', 'Retry') : t('确认并继续', 'Confirm and continue')} <CornerDownLeft size={14} />
        </button>
      </div>
    </div>
  )
}
