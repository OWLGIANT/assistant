/** 上传默认值与单篇文档共用的入库参数表单。 */
import type { IngestParameters } from '@/types/knowledge'

interface Props {
  value: IngestParameters
  onChange: (value: IngestParameters) => void
  disabled?: boolean
}

export function IngestParameterForm({ value, onChange, disabled }: Props) {
  function updateNumber(key: keyof IngestParameters, next: number) {
    onChange({ ...value, [key]: next })
  }

  return (
    <div className="kb-param-grid">
      <label>
        目标片段字数
        <input
          className="kb-input"
          type="number"
          min={100}
          max={8000}
          step={50}
          disabled={disabled}
          value={value.chunk_size}
          onChange={(event) => updateNumber('chunk_size', Number(event.target.value))}
        />
      </label>
      <label>
        重叠字数
        <input
          className="kb-input"
          type="number"
          min={0}
          max={2000}
          step={10}
          disabled={disabled}
          value={value.chunk_overlap}
          onChange={(event) => updateNumber('chunk_overlap', Number(event.target.value))}
        />
      </label>
      <label>
        最小段落边界
        <input
          className="kb-input"
          type="number"
          min={0}
          max={2000}
          step={10}
          disabled={disabled}
          value={value.min_chunk_chars}
          onChange={(event) => updateNumber('min_chunk_chars', Number(event.target.value))}
        />
      </label>
      <label>
        最深标题层级
        <select
          className="kb-input"
          disabled={disabled}
          value={value.heading_level}
          onChange={(event) => updateNumber('heading_level', Number(event.target.value))}
        >
          {[1, 2, 3, 4, 5, 6].map((level) => (
            <option key={level} value={level}>H{level}</option>
          ))}
        </select>
      </label>
      <label className="kb-param-check">
        <input
          type="checkbox"
          disabled={disabled}
          checked={value.faq_mode}
          onChange={(event) => onChange({ ...value, faq_mode: event.target.checked })}
        />
        FAQ 问答独立成片
      </label>
    </div>
  )
}
