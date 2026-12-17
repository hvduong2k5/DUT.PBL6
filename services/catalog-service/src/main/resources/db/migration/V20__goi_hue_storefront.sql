-- Preserve product IDs, old slugs, SKUs, prices, approval and inventory history.
-- V12 owns the first forty products. The five earlier showcase products are optional.
SELECT pg_advisory_xact_lock(2026112040);

CREATE TEMP TABLE storefront_seed (
    product_id uuid PRIMARY KEY,
    sku text UNIQUE NOT NULL,
    category_slug text NOT NULL,
    name text NOT NULL,
    description text NOT NULL,
    story text NOT NULL,
    cover text UNIQUE NOT NULL
) ON COMMIT DROP;

INSERT INTO storefront_seed VALUES
    ('9b200002-2026-4020-8020-000000000001', 'OM-MX-01', 'me-xung', 'Mè xửng giòn · 150 g',
     'Lớp bánh mỏng vỡ giòn, để lộ nhân đậu phộng bùi quyện vị ngọt của kẹo.',
     'Gói nhỏ vừa cho một buổi trà hai người. Bẻ đôi thanh mè xửng rồi nhấp một ngụm trà xanh để cảm nhận rõ vị đậu rang.', 'me-xung-gion-150-g.webp'),
    ('9b200002-2026-4020-8020-000000000002', 'OM-MX-02', 'me-xung', 'Mè xửng giòn · 300 g',
     'Vỏ bánh xốp nhẹ ôm lớp kẹo đậu phộng vàng óng, giòn ngay từ miếng đầu.',
     'Dọn vài thanh trên đĩa nhỏ cạnh ấm trà nóng. Phần bánh mỏng bên ngoài làm dịu vị ngọt đậm ở giữa, hợp để cả nhà nhâm nhi.', 'me-xung-gion-300-g.webp'),
    ('9b200002-2026-4020-8020-000000000003', 'OM-MX-03', 'me-xung', 'Mè xửng dẻo · 250 g',
     'Mè rang thơm lừng trên lớp kẹo dẻo màu hổ phách, xen những hạt đậu phộng bùi.',
     'Thử cắt miếng nhỏ và nhai chậm. Vị mè rang đến trước, sau đó là vị ngọt của kẹo và chút giòn của đậu phộng.', 'me-xung-deo-250-g.webp'),
    ('9b200002-2026-4020-8020-000000000004', 'OM-MX-04', 'me-xung', 'Mè xửng dẻo · 500 g',
     'Thanh kẹo dẻo mềm phủ mè trắng, vị ngọt đậm và thơm bùi ở cuối miếng.',
     'Gói lớn để chia thành nhiều phần nhỏ khi nhà có khách. Mè xửng hợp với trà nóng ít ngọt, nhất là trà sen có hương nhẹ.', 'me-xung-deo-500-g.webp'),
    ('9b200002-2026-4020-8020-000000000005', 'OM-MX-05', 'me-xung', 'Mè xửng mè đen',
     'Lớp mè đen rang dày, thơm đậm, tạo nét tương phản với phần kẹo dẻo bên trong.',
     'Một lựa chọn cho người thích vị hạt rang. Xếp xen với mè xửng trắng để có hai sắc màu và hai vị thơm trên cùng đĩa trà.', 'me-xung-me-den.webp'),
    ('9b200002-2026-4020-8020-000000000006', 'OM-MX-06', 'me-xung', 'Kẹo đậu phộng',
     'Hạt đậu phộng nằm sát nhau trong lớp kẹo vàng giòn, mỗi miếng đều bùi và thơm.',
     'Bẻ kẹo thành từng thanh nhỏ trước khi dọn. Một tách trà xanh hơi chát giúp cân bằng vị ngọt và làm nổi bật vị đậu.', 'keo-dau-phong.webp'),
    ('9b200002-2026-4020-8020-000000000007', 'OM-MX-07', 'me-xung', 'Kẹo gương',
     'Những mảnh kẹo mỏng trong màu hổ phách, điểm đậu phộng và mè, giòn tan khi cắn.',
     'Tên gọi gợi đến mặt kẹo trong và bóng như gương. Nhìn nghiêng dưới ánh sáng sẽ thấy rõ từng hạt đậu nằm trong lớp kẹo mỏng.', 'keo-guong.webp'),
    ('9b200002-2026-4020-8020-000000000008', 'OM-MX-08', 'me-xung', 'Mè xửng dẻo hai lớp',
     'Hai lớp kẹo mềm dẻo dưới lớp mè rang thơm, xen vị bùi của đậu phộng.',
     'Cắt ngang thanh kẹo để thấy rõ hai lớp. Dùng từng lát nhỏ với trà sen nóng, để vị ngọt lắng xuống sau mỗi ngụm trà.', 'me-xung-deo-hai-lop.webp'),
    ('9b200002-2026-4020-8020-000000000009', 'OM-MU-01', 'mut-hue', 'Mứt hạt sen · 300 g',
     'Hạt sen tròn phủ áo đường mỏng, bên trong mềm bở và bùi dịu.',
     'Dọn mứt trong chén sứ nhỏ cạnh trà sen. Hai món cùng hương sen, một bên ngọt bùi, một bên nhẹ và thanh.', 'mut-hat-sen-300-g.webp'),
    ('9b200002-2026-4020-8020-000000000010', 'OM-MU-02', 'mut-hue', 'Mứt hạt sen · 500 g',
     'Những hạt sen trắng ngà có lớp đường mịn, ngọt nhẹ rồi tan bùi trên đầu lưỡi.',
     'Phần lớn hợp với khay mứt ngày sum họp. Đặt cạnh mứt gừng để xen kẽ chút cay ấm giữa những miếng sen bùi.', 'mut-hat-sen-500-g.webp'),
    ('9b200002-2026-4020-8020-000000000011', 'OM-MU-03', 'mut-hue', 'Mứt gừng · 200 g',
     'Lát gừng mỏng có viền đường lấp lánh, vị ngọt mở đầu rồi chuyển sang cay ấm.',
     'Chọn một lát nhỏ nhâm nhi cùng trà nóng. Khi lớp đường tan dần, hương gừng hiện rõ và đọng lại lâu hơn.', 'mut-gung-200-g.webp'),
    ('9b200002-2026-4020-8020-000000000012', 'OM-MU-04', 'mut-hue', 'Mứt gừng · 500 g',
     'Gừng thái lát phủ đường, thơm nồng và có độ cay rõ sau vị ngọt đầu tiên.',
     'Một đĩa mứt gừng giữa bàn trà thường được chuyền tay từng lát. Có thể dùng kèm bánh in để cân bằng vị cay với vị bánh bùi nhẹ.', 'mut-gung-500-g.webp'),
    ('9b200002-2026-4020-8020-000000000013', 'OM-MU-05', 'mut-hue', 'Mứt dừa non · 200 g',
     'Dải dừa trắng ngà, mềm dẻo, béo nhẹ với những hạt đường mịn bám quanh.',
     'Gắp từng sợi dừa cuộn lỏng trên đĩa nhỏ. Dùng cùng trà xanh không đường để vị béo của dừa vừa đủ đọng lại.', 'mut-dua-non-200-g.webp'),
    ('9b200002-2026-4020-8020-000000000014', 'OM-MU-06', 'mut-hue', 'Mứt dừa non · 500 g',
     'Sợi dừa non dày, dẻo mềm và thơm béo, hợp để chia cùng cả nhà.',
     'Trong khay mứt nhiều màu, những dải dừa trắng làm dịu vị cay của gừng. Thử dùng xen kẽ hai món trong một buổi trà.', 'mut-dua-non-500-g.webp'),
    ('9b200002-2026-4020-8020-000000000015', 'OM-MU-07', 'mut-hue', 'Mứt gừng mật ong',
     'Lát gừng vàng óng mang vị cay thơm, dịu lại nhờ vị ngọt của mật ong.',
     'Khác với mứt gừng áo đường, điểm nhấn ở đây là hương mật. Một vài lát bên tách trà nhạt là vừa cho buổi chiều.', 'mut-gung-mat-ong.webp'),
    ('9b200002-2026-4020-8020-000000000016', 'OM-TR-01', 'tra-hue', 'Trà cung đình G8',
     'Trà thảo mộc dạng rời, hương thơm đan xen và nước trà có sắc vàng ấm.',
     'Dạng rời tiện để gia giảm lượng trà theo số người. Dùng ấm trong để ngắm màu nước thay đổi khi trà dần nở.', 'tra-cung-dinh-g8.webp'),
    ('9b200002-2026-4020-8020-000000000017', 'OM-TR-02', 'tra-hue', 'Trà cung đình G10',
     'Hộp 20 gói trà thảo mộc chia sẵn, tiện pha từng lần ở nhà hoặc mang theo.',
     'Đặt một gói trà cạnh chiếc cốc quen dùng ở bàn làm việc. Thử uống nguyên vị trước khi thêm đường để cảm nhận hương trà.', 'tra-cung-dinh-g10.webp'),
    ('9b200002-2026-4020-8020-000000000018', 'OM-TR-03', 'tra-hue', 'Trà cung đình túi lọc',
     'Hộp 30 túi lọc cho những lần pha nhanh, nước trà thơm dịu và dễ thưởng thức.',
     'Dạng túi lọc tiện khi chỉ muốn pha một tách. Nhấc túi ra khi trà vừa đạt độ đậm theo ý thích và dùng cùng bánh in.', 'tra-cung-dinh-tui-loc.webp'),
    ('9b200002-2026-4020-8020-000000000019', 'OM-TR-04', 'tra-hue', 'Trà lá sen',
     'Lá sen cắt nhỏ, hương mộc nhẹ và vị thanh, thích hợp cho người thích trà ít ngọt.',
     'Hương lá sen kín đáo hơn hương hoa. Dùng một ấm riêng và thưởng thức khi trà còn ấm để cảm nhận rõ mùi lá.', 'tra-la-sen.webp'),
    ('9b200002-2026-4020-8020-000000000020', 'OM-TR-05', 'tra-hue', 'Trà gừng',
     'Trà thơm mùi gừng, mở vị bằng chút cay nhẹ và để lại dư vị ấm.',
     'Một tách trà gừng rất hợp với buổi chiều mưa. Thử dùng cạnh mứt dừa non để vị béo mềm xen vào chút cay của trà.', 'tra-gung.webp'),
    ('9b200002-2026-4020-8020-000000000021', 'OM-TR-06', 'tra-hue', 'Trà atisô đỏ',
     'Nước trà đỏ ruby, chua thanh, nổi bật cả khi uống nóng lẫn khi thêm đá.',
     'Rót trà ra ly trong để thấy sắc đỏ tự nhiên của đài hoa. Có thể thêm một lát cam khi dùng lạnh để đổi vị.', 'tra-atiso-do.webp'),
    ('9b200002-2026-4020-8020-000000000022', 'OM-TR-07', 'tra-hue', 'Trà tim sen',
     'Những mầm sen xanh nhỏ cho nước trà có vị đắng đặc trưng và hậu vị dịu.',
     'Tim sen là phần mầm bên trong hạt sen. Người mới thưởng thức có thể thử một tách pha nhạt trước để làm quen với vị đắng.', 'tra-tim-sen.webp'),
    ('9b200002-2026-4020-8020-000000000023', 'OM-BA-01', 'banh-hue', 'Bánh đậu xanh trái cây · 10 cái',
     'Mười chiếc bánh nhỏ tạo hình trái cây, lớp vỏ bóng ôm phần đậu xanh mềm bùi.',
     'Một đĩa quả thu nhỏ để mời khách bên ấm trà. Cắn đôi chiếc bánh để thấy phần đậu vàng bên dưới những màu sắc tươi tắn.', 'banh-dau-xanh-trai-cay-10-cai.webp'),
    ('9b200002-2026-4020-8020-000000000024', 'OM-BA-02', 'banh-hue', 'Bánh in phục linh',
     'Bánh trắng mịn in hoa nổi, nhẹ xốp và tan dần khi chạm đầu lưỡi.',
     'Từng chiếc bánh hiện rõ nét khuôn trên mặt bột. Gói 50 cái tiện bày nhiều đĩa nhỏ để mời trà khi nhà đông khách.', 'banh-in-phuc-linh.webp'),
    ('9b200002-2026-4020-8020-000000000025', 'OM-BA-03', 'banh-hue', 'Bánh ép khô Huế',
     'Miếng bánh ép mỏng, vàng giòn, có vị mặn mà cho lúc muốn đổi món ăn vặt.',
     'Bẻ bánh thành miếng vừa ăn và thưởng thức ngay khi mở hộp để cảm nhận độ giòn. Có thể dùng thêm chút tương ớt tùy khẩu vị.', 'banh-ep-kho-hue.webp'),
    ('9b200002-2026-4020-8020-000000000026', 'OM-BA-04', 'banh-hue', 'Bánh tráng dừa non',
     'Bánh tráng mỏng thơm mùi dừa, béo nhẹ và có vị bùi dễ nhớ.',
     'Khi dọn bánh, bẻ thành những miếng vừa tay. Vị dừa dịu hợp với một ly trà atisô đỏ chua thanh.', 'banh-trang-dua-non.webp'),
    ('9b200002-2026-4020-8020-000000000027', 'OM-BA-05', 'banh-hue', 'Bánh đậu xanh trái cây · 20 cái',
     'Hộp 20 chiếc bánh nhiều màu, mỗi chiếc là một trái cây tí hon với nhân đậu xanh bùi.',
     'Dành cho bữa trà đông người hoặc làm quà chung. Bày bánh trên đĩa men trắng để những dáng quả nhỏ nổi bật hơn.', 'banh-dau-xanh-trai-cay-20-cai.webp'),
    ('9b200002-2026-4020-8020-000000000028', 'OM-KS-01', 'me-xung', 'Kẹo mè xửng hũ',
     'Viên mè xửng vừa miệng, dẻo thơm và phủ hạt mè, đựng trong hũ 250 g.',
     'Hũ nhỏ tiện lấy từng viên để mời khách. Dùng cùng trà ấm để vị mè rang và vị ngọt của kẹo hòa quyện.', 'keo-me-xung-hu.webp'),
    ('9b200002-2026-4020-8020-000000000029', 'OM-KS-02', 'me-xung', 'Mè xửng chuối gừng',
     'Vị ngọt đậm của chuối quyện với gừng cay nhẹ trong từng miếng mè xửng dẻo.',
     'Hương chuối chín hiện lên trước, tiếp đến là chút ấm của gừng. Thử cùng trà lá sen để làm dịu vị ngọt.', 'me-xung-chuoi-gung.webp'),
    ('9b200002-2026-4020-8020-000000000030', 'OM-KS-03', 'me-xung', 'Kẹo gừng',
     'Viên kẹo nhỏ thơm gừng, ngọt lúc đầu và cay ấm dần về sau.',
     'Hũ 100 g gọn để đặt trên bàn trà. Nếu đã quen với mứt gừng, đây là một cách khác để thưởng thức hương gừng giữa buổi.', 'keo-gung.webp'),
    ('9b200002-2026-4020-8020-000000000031', 'OM-KS-04', 'mut-hue', 'Hạt sen khô',
     'Hạt sen khô màu kem, khi nấu mềm có vị bùi, dùng được cho cả món ngọt và món mặn.',
     'Một phần có thể nấu chè sen, phần còn lại dùng cho cơm sen hoặc món hầm. Hạt sen bùi dịu hợp với vị ngọt nhẹ của nhãn.', 'hat-sen-kho.webp'),
    ('9b200002-2026-4020-8020-000000000032', 'OM-KS-05', 'mut-hue', 'Hạt sen sấy lạnh',
     'Hạt sen nhẹ xốp, giòn bùi và gọn trong gói 100 g để nhâm nhi.',
     'Dọn một chén nhỏ cạnh trà hoặc rắc lên món tráng miệng. Độ giòn của hạt sen tạo điểm nhấn cho những món mềm mịn.', 'hat-sen-say-lanh.webp'),
    ('9b200002-2026-4020-8020-000000000033', 'OM-KS-06', 'mut-hue', 'Bột hạt sen',
     'Hạt sen ở dạng bột mịn, màu kem nhạt và thơm bùi, tiện dùng trong bếp.',
     'Bột sen có thể dùng cho món chè sánh hoặc phối cùng bột làm bánh. Tham khảo cách chế biến ghi trên gói cho từng món.', 'bot-hat-sen.webp'),
    ('9b200002-2026-4020-8020-000000000034', 'OM-HQ-01', 'hop-qua', 'Bộ bốn gói mè xửng',
     'Hai gói giòn 150 g và hai gói dẻo 250 g, tổng cộng 800 g cho người thích cả hai vị.',
     'Thử miếng giòn trước rồi đến miếng dẻo để cảm nhận hai kết cấu rất khác nhau. Bốn gói riêng cũng tiện chia thành hai phần quà.', 'bo-bon-goi-me-xung.webp'),
    ('9b200002-2026-4020-8020-000000000035', 'OM-HQ-02', 'hop-qua', 'Hộp quà Đoàn Viên',
     'Mè xửng giòn 150 g, mứt hạt sen 150 g và trà cung đình 100 g trong hộp quà màu kem.',
     'Một hộp đủ cho một buổi trà nhỏ. Pha trà trước, dọn mứt sen và mè xửng ra hai đĩa để khách chọn giữa vị bùi mềm và giòn thơm.', 'hop-qua-doan-vien.webp'),
    ('9b200002-2026-4020-8020-000000000036', 'OM-HQ-03', 'hop-qua', 'Hộp quà Di sản Cố Đô',
     'Ba phần bằng nhau gồm mè xửng giòn, mè xửng dẻo và mứt hạt sen, mỗi phần 300 g.',
     'Từ lớp bánh giòn nhẹ đến kẹo dẻo thơm rồi hạt sen mềm bùi, hộp quà 900 g dành cho những dịp cả nhà cùng ngồi lại.', 'hop-qua-di-san-co-do.webp'),
    ('9b200002-2026-4020-8020-000000000037', 'OM-HQ-04', 'hop-qua', 'Hộp quà Hương Sen',
     'Trà sen, bánh sen và mè xửng sen cùng góp mặt trong một hộp quà theo chủ đề sen.',
     'Rót chén trà đầu tiên để thưởng hương sen, sau đó dùng bánh rồi đến mè xửng. Ba món gợi ba sắc thái của cùng một hương vị.', 'hop-qua-huong-sen.webp'),
    ('9b200002-2026-4020-8020-000000000038', 'OM-DS-01', 'dac-san-kho', 'Tinh dầu tràm · 100 ml',
     'Chai 100 ml với hương tràm đặc trưng, thoảng nét lá xanh và mùi gỗ ấm.',
     'Tràm gợi nhớ những khu vườn miền Trung sau mưa. Chai lớn phù hợp với người đã quen và yêu thích mùi hương này.', 'tinh-dau-tram-100-ml.webp'),
    ('9b200002-2026-4020-8020-000000000039', 'OM-DS-02', 'dac-san-kho', 'Tinh dầu tràm · 50 ml',
     'Hương tràm mộc, ấm và rõ nét trong chai nhỏ 50 ml.',
     'Chai nhỏ gọn để mang theo hoặc làm quà. Một lựa chọn khác bên cạnh bánh mứt dành cho người thích hương lá tràm.', 'tinh-dau-tram-50-ml.webp'),
    ('9b200002-2026-4020-8020-000000000040', 'OM-DS-03', 'dac-san-kho', 'Mắm ruốc Huế',
     'Mắm ruốc sánh mịn, màu nâu tím, vị mặn đậm và dậy mùi đặc trưng của bếp Huế.',
     'Một chút mắm ruốc làm nên nét riêng của nhiều món Huế. Thử dùng để nêm bún bò hoặc làm món thịt kho sả ruốc ăn với cơm nóng.', 'mam-ruoc-hue.webp'),
    ('9dbfde5e-d14c-4032-8722-c9629dc21b45', 'SKU-006-300', 'banh-hue', 'Bánh đậu xanh trái cây · 300 g',
     'Những dáng quả nhỏ xinh nhiều màu sắc, bên trong là lớp đậu xanh vàng mịn.',
     'Dọn trên đĩa nông để nhìn rõ từng dáng quả. Một chén trà sen bên cạnh làm nổi bật vị bùi của phần đậu.', 'banh-dau-xanh-trai-cay-300-g.webp'),
    ('f36a252f-b2fe-45c9-8365-cf04c086253c', 'MX-500', 'me-xung', 'Mè xửng giòn · 500 g',
     'Lớp bánh giòn xốp bao lấy nhân đậu phộng thơm bùi trong hộp 500 g.',
     'Đặt hộp bánh giữa bàn và bẻ từng thanh để chia cùng khách. Vị ngọt giòn của mè xửng hợp với trà nóng vừa pha.', 'me-xung-gion-500-g.webp'),
    ('6bd647a6-badb-4479-8dc7-99e88b2df453', 'SKU-002-200', 'me-xung', 'Mè xửng dẻo Ngự Trà',
     'Miếng mè xửng dẻo phủ mè rang, ngọt đậm vị mật mía và thơm bùi khi nhai.',
     'Ngự Trà dành cho lúc muốn ngồi lâu bên ấm trà. Cắt thanh kẹo thành lát vừa miệng và thưởng thức xen giữa các tuần trà.', 'me-xung-deo-ngu-tra.webp'),
    ('0a59b838-b4c4-4fe0-bc96-caedbbc238d1', 'SKU-011-150', 'tra-hue', 'Trà sen Bách Diệp Tịnh Tâm',
     'Hương sen thanh thoát trên nền trà xanh, thoảng vị chát nhẹ rồi dịu dần.',
     'Thưởng thức chén đầu khi trà còn ấm để cảm nhận hương hoa. Đến chén thứ hai, thử dùng kèm một chiếc bánh đậu xanh nhỏ.', 'tra-sen-bach-diep-tinh-tam.webp'),
    ('8d443f4e-6ae4-45b9-bf4d-2098c68e082d', 'SKU-009-500', 'hop-qua', 'Hộp quà Cố Đô Ngự Thiện',
     'Hộp quà sắc đỏ với năm vị bánh mứt, dành tặng gia đình trong những dịp sum vầy.',
     'Mỗi người chọn một thức quà hợp ý rồi cùng chia sẻ bên ấm trà. Sự phong phú của bánh và mứt khiến hộp quà hợp với nhiều thế hệ.', 'hop-qua-co-do-ngu-thien.webp');

-- Only enrich the original fixtures. Keep later staff edits on repeated runs.
DELETE FROM storefront_seed s WHERE NOT EXISTS (
    SELECT 1 FROM products p JOIN product_variants v ON v.product_id = p.id
    WHERE p.id = s.product_id AND v.sku_code = s.sku
      AND ((p.created_by = 'pbl6-40-demo' AND p.version = 0)
        OR (s.sku NOT LIKE 'OM-%' AND p.version = 2))
);

UPDATE categories c
SET name = g.name, position = g.position, version = c.version + 1
FROM (VALUES
    ('me-xung', 'Mè xửng & kẹo', 1),
    ('banh-hue', 'Bánh Huế', 2),
    ('mut-hue', 'Mứt & hạt sen', 3),
    ('tra-hue', 'Trà Huế', 4),
    ('hop-qua', 'Hộp quà', 5),
    ('dac-san-kho', 'Đặc sản khác', 6)
) g(slug, name, position)
WHERE c.slug = g.slug AND c.id::text LIKE '9b200001-2026-4020-8020-%'
  AND c.version = 0 AND (c.name, c.position) IS DISTINCT FROM (g.name, g.position);

UPDATE products p
SET category_id = c.id, name = s.name, description = s.description,
    story = s.story, version = p.version + 1
FROM storefront_seed s JOIN categories c ON c.slug = s.category_slug
WHERE p.id = s.product_id AND c.is_active;

-- Only hide obsolete fixture categories when no products or children depend on them.
UPDATE categories c SET is_active = false, version = c.version + 1
WHERE c.is_active AND c.id IN (
    '606697d3-25fc-45d8-9b96-369368069c0f', '1975149e-d3d8-43ad-b47c-13a106ba9b59',
    '6d9f36ca-9df2-4cd5-8bb7-5cf8410fe367', 'b9de8390-fd90-4df4-b224-1e66ddee00a5',
    'c4d2d197-e2b0-42d4-864e-2cc18a489525', '9b200001-2026-4020-8020-000000000005')
  AND NOT EXISTS (SELECT FROM products WHERE category_id = c.id)
  AND NOT EXISTS (SELECT FROM categories WHERE parent_id = c.id);

-- Retain the identity of the original demo pictures. Do not replace staff uploads.
UPDATE product_images i SET
    object_key = 'images/catalog/v1/' || CASE WHEN i.role = 'COVER' THEN s.cover ELSE 'khay-banh-mut.webp' END,
    alt_text = CASE WHEN i.role = 'COVER' THEN s.name ELSE 'Khay bánh mứt dùng cùng trà' END,
    position = CASE WHEN i.role = 'COVER' THEN 0 ELSE 1 END,
    scan_status = 'PENDING', scanned_at = NULL, version = i.version + 1
FROM storefront_seed s
WHERE s.product_id = i.product_id AND i.media_status = 'APPROVED'
  AND i.id IN (
    'ef99d322-c97d-4bc8-816a-95defb4e75f0', 'c8d81ffb-48c7-4869-9db4-e2fdef9bbb22',
    '6eec6e7b-38c6-4ea3-88e4-ecef49e5c05b', 'a918adfa-e444-4d29-8af1-d08b463da728',
    '75aabc75-d976-4865-b6ac-ac49384ac9d6', '3444d856-5a1a-428a-b08b-ad3ca5609113')
  AND (i.object_key LIKE 'https://lh3.googleusercontent.com/aida-public/%'
    OR i.object_key = 'https://cdn.omama.vn/product.jpg');

-- Static, versioned web illustrations. No scan result, stock or certificate is inferred.
INSERT INTO product_images(product_id, object_key, alt_text, role, media_status, uploaded_by)
SELECT s.product_id, 'images/catalog/v1/' || s.cover, s.name, 'COVER', 'APPROVED', 'storefront-seed-v1'
FROM storefront_seed s
WHERE NOT EXISTS (SELECT FROM product_images i WHERE i.product_id = s.product_id AND i.role = 'COVER');
