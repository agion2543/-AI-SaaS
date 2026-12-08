// Honest copy for the send-code response: only the explicit-development
// fixed code may mention 123456; hosted SMS must read as a real text.
export function smsSentMessage(response) {
  const delivery = response?.data?.delivery || response?.delivery
  if (delivery === 'dev_fixed') return '验证码已发送（开发模式填 123456）'
  return '验证码已发送，请查收短信'
}
