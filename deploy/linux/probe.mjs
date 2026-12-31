// This fixture runs inside the isolated bot container. Both addresses are loopback only.
import assert from 'node:assert/strict'

const admin = 'http://127.0.0.1:3010/api'
const get = path => fetch(admin + path, { signal: AbortSignal.timeout(3000) })
const session = await get('/session')
assert.equal(session.status, 200)
const data = await session.json()
assert.equal(data.authenticated, false)
assert.equal(data.setupRequired, true)
assert.equal((await get('/overview')).status, 401)
console.log('PASS /api/session 200, unconfigured, /api/overview 401')

const bot = 10000002
const user = 10000003
const ws = new WebSocket('ws://127.0.0.1:16701/?access_token=synthetic-lab-only')
const send = body => ws.send(JSON.stringify(body))
const event = { self_id: bot, time: Math.floor(Date.now() / 1000) }
const timer = setTimeout(() => { throw new Error('OneBot /help timed out') }, 15000)

ws.onerror = () => { throw new Error('OneBot connection failed') }
ws.onopen = () => {
  send({ ...event, post_type: 'meta_event', meta_event_type: 'lifecycle', sub_type: 'connect' })
  send({
    ...event, post_type: 'message', message_type: 'private', sub_type: 'friend',
    message_id: 101, user_id: user, sender: { user_id: user, nickname: 'fixture' },
    raw_message: '/help', message: [{ type: 'text', data: { text: '/help' } }]
  })
}
ws.onmessage = ({ data }) => {
  const { action, params, echo } = JSON.parse(data)
  send({ status: 'ok', retcode: 0, data: { message_id: 102 }, echo })
  if (action !== 'send_private_msg') return
  assert.equal(Number(params.user_id), user)
  const message = JSON.stringify(params.message)
  assert.match(message, /OneBot \+ ZeroBot \+ Golang/)
  assert.ok(message.includes('/服务列表'))
  clearTimeout(timer)
  console.log('PASS synthetic OneBot /help → private help response')
  ws.close()
  // Some OneBot implementations never finish the closing handshake.
  setTimeout(() => process.exit(0), 500).unref()
}
