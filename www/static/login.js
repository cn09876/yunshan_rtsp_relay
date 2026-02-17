document.getElementById('loginForm').addEventListener('submit', function(e) {
    e.preventDefault();
    const formData = new FormData(this);
    fetch('/api/login', {
        method: 'POST',
        body: formData
    }).then(r => r.json()).then(data => {
        if (data.success) {
            window.location.href = '/';
        } else {
            document.getElementById('error').textContent = data.message || '登录失败';
        }
    }).catch(err => {
        document.getElementById('error').textContent = '登录失败: ' + err.message;
    });
});

