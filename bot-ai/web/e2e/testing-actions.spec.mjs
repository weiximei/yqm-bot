import { createServer } from 'node:http'
import { createHash } from 'node:crypto'
import { mkdir, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { expect, test } from './workbench.mjs'

/** 启动独立测试页及同源 JSON、下载接口。
 * @returns {Promise<{url:string, close:Function}>} 夹具地址和回收入口。
 */
async function actionSite() {
  const html = `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>动作夹具</title>
    <style>#drag,#drop{display:inline-block;padding:20px;border:1px solid} #scroll{height:70px;overflow:auto} #scroll div{height:1000px}</style>
    <button id="gestures">手势</button><input id="keys" aria-label="键盘">
    <input id="check" type="checkbox"><input id="radio" type="radio"><button id="disabled" disabled>禁用</button>
    <div id="drag" draggable="true">拖拽源</div><div id="drop">投放区</div>
    <div id="scroll"><div></div></div><p class="row">一</p><p class="row">二</p>
    <p id="hide" hidden>不显示</p><input id="file" type="file"><a id="download" href="/download">下载</a>
    <input id="condition" aria-label="条件结果"><p id="events"></p>
    <script>
      const element = (id) => document.getElementById(id)
      const flag = (attribute) => element('events').setAttribute(attribute, 'yes')
      element('gestures').onmouseenter = () => flag('data-hover')
      element('gestures').ondblclick = () => flag('data-double')
      element('gestures').oncontextmenu = (event) => { event.preventDefault(); flag('data-right') }
      let keys = 0
      element('keys').onkeydown = (event) => { if (event.key === 'Enter') element('events').dataset.keys = String(++keys) }
      element('drag').ondragstart = (event) => event.dataTransfer.setData('text/plain', 'fixture')
      element('drop').ondragover = (event) => event.preventDefault()
      element('drop').ondrop = (event) => { event.preventDefault(); flag('data-drop') }
      element('scroll').onscroll = () => flag('data-scroll')
      element('file').onchange = () => element('events').dataset.upload = element('file').files[0].name
    </script></html>`
  const server = createServer((request, response) => {
    if (request.url === '/download') {
      response.writeHead(200, {
        'Content-Type': 'text/plain',
        'Content-Disposition': 'attachment; filename="sample.txt"'
      })
      response.end('download evidence')
      return
    }
    if (request.url === '/api/demo' && request.method === 'POST') {
      let content = ''
      request.setEncoding('utf8')
      request.on('data', (part) => {
        content += part
      })
      request.on('end', () => {
        response.writeHead(201, { 'Content-Type': 'application/json' })
        response.end(JSON.stringify({ data: JSON.parse(content) }))
      })
      return
    }
    response.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' })
    response.end(html)
  })
  await new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(0, '127.0.0.1', resolve)
  })
  return {
    url: 'http://127.0.0.1:' + server.address().port,
    close: () => new Promise((resolve) => server.close(resolve))
  }
}

test('YAML 浏览器动作、断言、文件、同源 JSON 请求和步骤块在真实页面执行', async ({
  page,
  workbench
}) => {
  test.setTimeout(55000)
  const site = await actionSite()
  try {
    const response = await page.request.put(workbench.url + '/api/v1/testing/projects', {
      data: { name: '扩展动作项目', environments: [{ name: 'QA', url: site.url }] }
    })
    expect(response.ok()).toBe(true)
    const project = await response.json()
    const fixtures = join(workbench.directory, 'test', project.directory, 'fixtures')
    await mkdir(fixtures, { recursive: true })
    await writeFile(join(fixtures, 'order.txt'), 'upload fixture')

    await page.goto(workbench.url + '/?workspace=testing')
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await main.getByRole('button', { name: '管理项目', exact: true }).click()
    await main.getByRole('button', { name: '打开 扩展动作项目', exact: true }).click()
    await page.getByRole('button', { name: '用例库', exact: true }).click()
    await main.getByRole('button', { name: '手动新建用例' }).click()
    await main.getByRole('button', { name: '编辑 YAML' }).click()
    const yaml = page.getByRole('dialog', { name: '编辑用例 YAML' })
    await yaml.getByRole('textbox', { name: '用例 YAML', exact: true }).fill(`schemaVersion: 1
name: 验证常见浏览器动作
steps:
  - {name: 打开动作页, phase: prepare, action: open, value: /}
  - {name: 悬停, phase: verify, action: hover, locator: css, target: '#gestures'}
  - {name: 双击, phase: verify, action: double_click, locator: xpath, target: "//*[@id='gestures']"}
  - {name: 右键, phase: verify, action: right_click, locator: css, target: '#gestures'}
  - {name: 检查悬停, phase: verify, action: attribute_equals, locator: css, target: '#events', attribute: data-hover, value: 'yes'}
  - {name: 检查双击, phase: verify, action: attribute_equals, locator: css, target: '#events', attribute: data-double, value: 'yes'}
  - {name: 检查右键, phase: verify, action: attribute_equals, locator: css, target: '#events', attribute: data-right, value: 'yes'}
  - {name: 拖拽, phase: verify, action: drag, locator: css, target: '#drag', destination: '#drop'}
  - {name: 检查拖拽, phase: verify, action: attribute_equals, locator: css, target: '#events', attribute: data-drop, value: 'yes'}
  - {name: 滚动, phase: verify, action: scroll, locator: css, target: '#scroll', scrollY: 150}
  - {name: 检查滚动, phase: verify, action: attribute_equals, locator: css, target: '#events', attribute: data-scroll, value: 'yes'}
  - {name: 勾选, phase: verify, action: check, locator: css, target: '#check'}
  - {name: 验证选中, phase: verify, action: checked, locator: css, target: '#check'}
  - {name: 取消勾选, phase: verify, action: uncheck, locator: css, target: '#check'}
  - {name: 验证未选中, phase: verify, action: unchecked, locator: css, target: '#check'}
  - {name: 单选, phase: verify, action: check, locator: css, target: '#radio'}
  - {name: 检查单选, phase: verify, action: checked, locator: css, target: '#radio'}
  - {name: 检查隐藏, phase: verify, action: hidden, locator: css, target: '#hide'}
  - {name: 检查缺失, phase: verify, action: hidden, locator: css, target: '#missing'}
  - {name: 检查禁用, phase: verify, action: disabled, locator: css, target: '#disabled'}
  - {name: 检查两行, phase: verify, action: count_equals, locator: css, target: '.row', count: 2}
  - {name: 检查零行, phase: verify, action: count_equals, locator: css, target: '.missing', count: 0}
  - {name: 上传文件, phase: verify, action: upload, locator: css, target: '#file', value: order.txt}
  - {name: 验证上传, phase: verify, action: attribute_equals, locator: css, target: '#events', attribute: data-upload, value: order.txt}
  - name: 下载并核对文件内容
    phase: verify
    action: download
    locator: css
    target: '#download'
    value: sample.txt
    expectedDownloadText: '{{expectedFile}}'
    expectedSHA256: '${createHash('sha256').update('download evidence').digest('hex')}'
  - name: 判断输入进入分支
    phase: verify
    action: if
    condition: {left: '{{mode}}', right: 'yes'}
    steps:
      - {name: 成立时填写, action: fill, locator: css, target: '#condition', value: yes}
    elseSteps:
      - {name: 另一分支, action: fill, locator: css, target: '#condition', value: no}
  - {name: 校验成立分支, phase: verify, action: value_equals, locator: css, target: '#condition', value: yes}
  - name: 验证另一分支
    phase: verify
    action: if
    condition: {left: '{{mode}}', right: 'no'}
    steps:
      - {name: 另一分支失败保护, action: fill, locator: css, target: '#missing', value: no}
    elseSteps:
      - {name: 条件不成立时填写, action: fill, locator: css, target: '#condition', value: else}
  - {name: 校验另一分支, phase: verify, action: value_equals, locator: css, target: '#condition', value: else}
  - name: 循环按键并检查编号
    phase: verify
    action: repeat
    times: 3
    steps:
      - {name: 按回车键, action: press, locator: css, target: '#keys', value: Enter}
      - {name: 核对本次编号, action: attribute_equals, locator: css, target: '#events', attribute: data-keys, value: '{{iteration}}'}
  - name: 请求并校验响应字段
    phase: verify
    action: http_request
    value: /api/demo
    method: POST
    expectedStatus: 201
    body: '{"name":"{{mode}}"}'
    jsonPath: /data/name
    expectedJSON: '"{{expectedMode}}"'
`)
    await yaml.getByRole('button', { name: '校验并应用' }).click()
    await expect(yaml).toBeHidden()
    await main
      .getByText(/1 · 打开动作页/)
      .locator('../..')
      .getByRole('button', { name: '编辑步骤' })
      .click()
    const stepEditor = page.getByRole('dialog', { name: '用例步骤与断言' })
    await stepEditor.getByLabel('动作').selectOption('download')
    await expect(stepEditor.getByRole('textbox', { name: '预期文件名（可选）' })).toHaveValue('')
    await stepEditor.getByRole('button', { name: '取消', exact: true }).click()
    await main.getByRole('button', { name: '保存用例', exact: true }).click()
    await main.getByRole('button', { name: '运行当前', exact: true }).click()
    const settings = page.getByRole('dialog', { name: '运行设置' })
    await settings
      .getByLabel('本轮输入')
      .fill('mode=yes\nexpectedMode=yes\nexpectedFile=download evidence')
    await settings.getByRole('button', { name: '开始运行' }).click()
    await expect(main.getByRole('button', { name: '按原版本复测' })).toBeEnabled({ timeout: 22000 })
    const id = new URL(page.url()).searchParams.get('detail')
    const report = await workbench.get('/api/v1/testing/runs/' + id)
    expect(
      report.status,
      JSON.stringify(report.results.filter((result) => result.status !== 'passed'))
    ).toBe('passed')
    expect(report.results).toHaveLength(31)
    const evidence = main.getByRole('link', { name: '下载 sample.txt' })
    await expect(evidence).toBeVisible()
    const file = await page.request.get(
      new URL(await evidence.getAttribute('href'), workbench.url).href
    )
    expect(file.headers()['content-type']).toBe('application/octet-stream')
    expect(await file.text()).toBe('download evidence')

    for (const [parameters, actual] of [
      [
        { mode: 'yes', expectedMode: '不同', expectedFile: 'download evidence' },
        'HTTP 响应 JSON 与预期不一致'
      ],
      [{ mode: 'yes', expectedMode: 'yes', expectedFile: '不同' }, '下载文件内容与预期文本不符']
    ]) {
      const rejected = await page.request.post(workbench.url + '/api/v1/testing/runs', {
        data: { start: { ...report.start, requestId: '', parameters } }
      })
      expect(rejected.ok()).toBe(true)
      const failure = await rejected.json()
      const failurePath = '/api/v1/testing/runs/' + failure.id
      await expect.poll(async () => (await workbench.get(failurePath)).status).toBe('failed')
      const failed = await workbench.get(failurePath)
      expect(failed.results.find((result) => result.status === 'failed')).toMatchObject({ actual })
    }
  } finally {
    await site.close()
  }
})
