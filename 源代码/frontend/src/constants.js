export const FACES = [
  { score: 1, face: '😵', label: '完全不懂', hint: '完全没有理解' },
  { score: 2, face: '😟', label: '比较困难', hint: '理解程度较低' },
  { score: 3, face: '😐', label: '有点模糊', hint: '部分理解' },
  { score: 4, face: '🙂', label: '基本明白', hint: '基本理解' },
  { score: 5, face: '😊', label: '比较明白', hint: '理解程度较好' },
  { score: 6, face: '🤩', label: '非常明白', hint: '完全理解' },
]

// 3 分及以下视为较低分，提交时必须附带至少一项原因。
export const LOW_SCORE_MAX = 3

export const REASON_TAGS = [
  { code: 'cant_follow', label: '听不懂' },
  { code: 'too_fast', label: '讲得太快' },
  { code: 'too_hard', label: '内容太难' },
  { code: 'few_examples', label: '例子太少' },
  { code: 'unclear_focus', label: '重点不清晰' },
  { code: 'too_slow', label: '节奏太慢' },
  { code: 'board_unclear', label: '板书看不清' },
  { code: 'little_interaction', label: '互动太少' },
]
