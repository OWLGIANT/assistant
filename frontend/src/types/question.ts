/** Agent 结构化提问契约:与后端 schemas/question.py 一一对应。 */

export type QuestionSelectionMode = 'single' | 'multiple' | 'none'

export type QuestionStatus = 'pending' | 'answered' | 'skipped' | 'expired'

export interface QuestionOption {
  /** 提交给后端的稳定值 */
  value: string
  /** 选项主标题 */
  label: string
  /** 灰色补充说明 */
  description: string
}

export interface ChatQuestion {
  question_id: string
  title: string
  description: string
  selection_mode: QuestionSelectionMode
  options: QuestionOption[]
  allow_custom: boolean
  allow_skip: boolean
  min_selections: number
  max_selections: number
  max_custom_length: number
  expires_at: string | null
}

export interface QuestionAnswer {
  selected_values: string[]
  custom_text: string
  skipped: boolean
}

export interface QuestionAnswerRequest extends QuestionAnswer {
  stream: boolean
}

export interface QuestionRequestedData {
  run_id: string
  session_id: string
  question: ChatQuestion
}

/** 前端卡片状态:提交中/网络失败只存在于本地。 */
export type QuestionCardStatus =
  | QuestionStatus
  | 'submitting'
  | 'failed'

export interface QuestionState {
  data: ChatQuestion
  runId: string
  status: QuestionCardStatus
  selectedValues: string[]
  customText: string
  error?: string
  /** 提交成功后用于锁定展示的答案 */
  submittedAnswer?: QuestionAnswer
}
