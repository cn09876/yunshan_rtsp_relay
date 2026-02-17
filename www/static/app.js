// CSRF Token管理
let csrfToken = '';

// 页面导航
document.addEventListener('DOMContentLoaded', function() {
    // 菜单点击事件
    document.querySelectorAll('.menu-item').forEach(item => {
        item.addEventListener('click', function(e) {
            e.preventDefault();
            const page = this.getAttribute('data-page');
            showPage(page);
        });
    });
    
    // 默认显示系统状态页面
    showPage('status');
    loadConfig();
    
    // 如果当前在系统状态页面，开始定时刷新
    if (document.getElementById('page-status').classList.contains('active')) {
        startStatusRefresh();
    }
});

function showPage(pageName) {
    // 隐藏所有页面
    document.querySelectorAll('.page').forEach(page => {
        page.classList.remove('active');
    });
    
    // 显示选中的页面
    document.getElementById('page-' + pageName).classList.add('active');
    
    // 更新菜单状态
    document.querySelectorAll('.menu-item').forEach(item => {
        item.classList.remove('active');
        if (item.getAttribute('data-page') === pageName) {
            item.classList.add('active');
        }
    });
    
    // 根据页面类型启动或停止定时刷新
    if (pageName === 'status') {
        startStatusRefresh();
    } else {
        stopStatusRefresh();
    }
}

// WebSocket连接
let statusWebSocket = null;

function startStatusRefresh() {
    // 建立WebSocket连接
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const wsUrl = protocol + '//' + window.location.host + '/ws/status';
    
    try {
        statusWebSocket = new WebSocket(wsUrl);
        
        statusWebSocket.onopen = function() {
            console.log('WebSocket连接已建立');
        };
        
        statusWebSocket.onmessage = function(event) {
            const data = JSON.parse(event.data);
            updateStatus(data);
        };
        
        statusWebSocket.onerror = function(error) {
            console.error('WebSocket错误:', error);
            // 如果WebSocket失败，回退到HTTP轮询
            setTimeout(() => {
                if (!statusWebSocket || statusWebSocket.readyState !== WebSocket.OPEN) {
                    startStatusRefresh();
                }
            }, 2000);
        };
        
        statusWebSocket.onclose = function() {
            console.log('WebSocket连接已关闭');
            // 尝试重连
            setTimeout(startStatusRefresh, 2000);
        };
    } catch (err) {
        console.error('创建WebSocket失败:', err);
    }
}

function stopStatusRefresh() {
    if (statusWebSocket) {
        statusWebSocket.close();
        statusWebSocket = null;
    }
}

// 更新系统状态显示
function updateStatus(data) {
    // 更新系统信息
    document.getElementById('startTime').textContent = data.start_time || '-';
    document.getElementById('uptime').textContent = data.uptime || '-';
    document.getElementById('cpuCores').textContent = data.cpu_cores || '-';
    document.getElementById('goroutines').textContent = data.goroutines || '-';
    document.getElementById('memoryAlloc').textContent = data.memory_alloc || '-';
    document.getElementById('totalPullRate').textContent = data.total_pull_rate || '-';
    document.getElementById('totalPushRate').textContent = data.total_push_rate || '-';
    
    // 更新流状态表格
    const tbody = document.getElementById('statusBody');
    tbody.innerHTML = '';
    
    if (data.streams && data.streams.length > 0) {
        data.streams.forEach(stream => {
            const tr = document.createElement('tr');
            
            // 推流状态字符串
            let pushStatusStr = '';
            let pushRateStr = '';
            if (stream.push_status && stream.push_status.length > 0) {
                stream.push_status.forEach((ps, idx) => {
                    if (idx > 0) {
                        pushStatusStr += ' / ';
                        pushRateStr += ' / ';
                    }
                    pushStatusStr += ps.status || '-';
                    pushRateStr += ps.rate || '-';
                });
            } else {
                pushStatusStr = '-';
                pushRateStr = '-';
            }
            
            tr.innerHTML = '<td>' + stream.id + '</td>' +
                '<td>' + (stream.codec_type || '未知') + '</td>' +
                '<td>' + (stream.pull_status || '-') + '</td>' +
                '<td>' + (stream.pull_rate || '-') + '</td>' +
                '<td>' + (stream.push_count || 0) + '</td>' +
                '<td>' + pushStatusStr + '</td>' +
                '<td>' + pushRateStr + '</td>';
            tbody.appendChild(tr);
        });
    }
}

// 加载配置信息
function loadConfig() {
    fetch('/api/config').then(r => r.json()).then(data => {
        // 保存CSRF token
        if (data.token) {
            csrfToken = data.token;
        }
        
        // 加载系统设置
        if (data.http) {
            document.getElementById('username').value = data.http.username || '';
            document.getElementById('port').value = data.http.port || 8080;
        }
        
        // 加载流配置
        loadStreams(data.streams || []);
    }).catch(err => {
        console.error('加载配置失败:', err);
        alert('加载配置失败: ' + err.message);
    });
}

// 加载流列表
function loadStreams(streams) {
    const tbody = document.getElementById('streamsBody');
    tbody.innerHTML = '';
    
    streams.forEach((stream, idx) => {
        const tr = document.createElement('tr');
        const push0 = stream.push_urls && stream.push_urls[0] ? stream.push_urls[0] : '';
        const push1 = stream.push_urls && stream.push_urls[1] ? stream.push_urls[1] : '';
        const push2 = stream.push_urls && stream.push_urls[2] ? stream.push_urls[2] : '';
        
        tr.innerHTML = '<td>' + (idx + 1) + '</td>' +
            '<td><input type="text" class="pull-url" value="' + escapeHtml(stream.pull_url || '') + '" data-idx="' + idx + '"></td>' +
            '<td><input type="text" class="push-url" value="' + escapeHtml(push0) + '" data-idx="' + idx + '" data-push="0"></td>' +
            '<td><input type="text" class="push-url" value="' + escapeHtml(push1) + '" data-idx="' + idx + '" data-push="1"></td>' +
            '<td><input type="text" class="push-url" value="' + escapeHtml(push2) + '" data-idx="' + idx + '" data-push="2"></td>' +
            '<td><button onclick="saveStream(' + idx + ')">保存</button> ' +
            '<button class="btn-danger" onclick="deleteStream(' + idx + ')">删除</button></td>';
        tbody.appendChild(tr);
    });
}

// HTML转义
function escapeHtml(text) {
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
}

// 保存流配置
function saveStream(idx) {
    const row = document.querySelectorAll('#streamsBody tr')[idx];
    if (!row) {
        alert('无效的流索引');
        return;
    }
    
    const pullUrl = row.querySelector('.pull-url').value.trim();
    const pushUrls = [];
    row.querySelectorAll('.push-url').forEach(input => {
        if (input.value.trim()) {
            pushUrls.push(input.value.trim());
        }
    });
    
    if (!pullUrl) {
        alert('拉流地址不能为空');
        return;
    }
    
    if (pushUrls.length === 0) {
        alert('至少需要一个推流地址');
        return;
    }
    
    fetch('/api/config/streams', {
        method: 'PUT',
        headers: {
            'Content-Type': 'application/json',
            'X-CSRF-Token': csrfToken
        },
        body: JSON.stringify({idx: idx, pull_url: pullUrl, push_urls: pushUrls})
    }).then(r => r.json()).then(data => {
        if (data.success) {
            alert('保存成功');
            location.reload();
        } else {
            alert('保存失败: ' + (data.message || '未知错误'));
        }
    }).catch(err => {
        alert('保存失败: ' + err.message);
    });
}

// 删除流
function deleteStream(idx) {
    if (!confirm('确定要删除这个流吗？')) return;
    
    fetch('/api/config/streams', {
        method: 'DELETE',
        headers: {
            'Content-Type': 'application/json',
            'X-CSRF-Token': csrfToken
        },
        body: JSON.stringify({idx: idx})
    }).then(r => r.json()).then(data => {
        if (data.success) {
            alert('删除成功');
            location.reload();
        } else {
            alert('删除失败: ' + (data.message || '未知错误'));
        }
    }).catch(err => {
        alert('删除失败: ' + err.message);
    });
}

// 显示添加流对话框
function showAddStreamDialog() {
    document.getElementById('addStreamDialog').classList.add('active');
    // 清空输入框
    document.getElementById('newPullUrl').value = '';
    document.getElementById('newPushUrl1').value = '';
    document.getElementById('newPushUrl2').value = '';
    document.getElementById('newPushUrl3').value = '';
}

// 关闭添加流对话框
function closeAddStreamDialog() {
    document.getElementById('addStreamDialog').classList.remove('active');
}

// 确认添加流
function confirmAddStream() {
    const pullUrl = document.getElementById('newPullUrl').value.trim();
    const pushUrl1 = document.getElementById('newPushUrl1').value.trim();
    const pushUrl2 = document.getElementById('newPushUrl2').value.trim();
    const pushUrl3 = document.getElementById('newPushUrl3').value.trim();
    
    if (!pullUrl) {
        alert('拉流地址不能为空');
        return;
    }
    
    if (!pushUrl1) {
        alert('推流地址1不能为空');
        return;
    }
    
    const pushUrls = [pushUrl1];
    if (pushUrl2) pushUrls.push(pushUrl2);
    if (pushUrl3) pushUrls.push(pushUrl3);
    
    if (pushUrls.length > 3) {
        alert('推流地址最多3个');
        return;
    }
    
    fetch('/api/config/streams', {
        method: 'POST',
        headers: {
            'Content-Type': 'application/json',
            'X-CSRF-Token': csrfToken
        },
        body: JSON.stringify({pull_url: pullUrl, push_urls: pushUrls})
    }).then(r => r.json()).then(data => {
        if (data.success) {
            alert('添加成功');
            closeAddStreamDialog();
            location.reload();
        } else {
            alert('添加失败: ' + (data.message || '未知错误'));
        }
    }).catch(err => {
        alert('添加失败: ' + err.message);
    });
}

// 保存系统设置（端口）
function saveSystemSettings() {
    const port = parseInt(document.getElementById('port').value);
    
    if (isNaN(port) || port <= 0 || port > 65535) {
        alert('端口号必须在1-65535之间');
        return;
    }
    
    fetch('/api/config/settings', {
        method: 'PUT',
        headers: {
            'Content-Type': 'application/json',
            'X-CSRF-Token': csrfToken
        },
        body: JSON.stringify({port: port})
    }).then(r => r.json()).then(data => {
        if (data.success) {
            alert('保存成功，请重启程序使端口生效');
        } else {
            alert('保存失败: ' + (data.message || '未知错误'));
        }
    }).catch(err => {
        alert('保存失败: ' + err.message);
    });
}

// 保存密码设置
function savePasswordSettings() {
    const username = document.getElementById('username').value.trim();
    const password = document.getElementById('password').value;
    
    if (!username) {
        alert('用户名不能为空');
        return;
    }
    
    fetch('/api/config/settings', {
        method: 'PUT',
        headers: {
            'Content-Type': 'application/json',
            'X-CSRF-Token': csrfToken
        },
        body: JSON.stringify({username: username, password: password})
    }).then(r => r.json()).then(data => {
        if (data.success) {
            alert('保存成功');
            document.getElementById('password').value = '';
        } else {
            alert('保存失败: ' + (data.message || '未知错误'));
        }
    }).catch(err => {
        alert('保存失败: ' + err.message);
    });
}
