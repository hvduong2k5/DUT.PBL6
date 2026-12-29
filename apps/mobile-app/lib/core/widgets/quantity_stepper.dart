import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

/// − number +, where the number opens a field for typing larger quantities.
class QuantityStepper extends StatelessWidget {
  const QuantityStepper({
    super.key,
    required this.value,
    required this.max,
    required this.onChanged,
  });
  final int value;

  /// The most that can be bought; a larger [value] can only be reduced.
  final int max;

  /// Null while the quantity cannot change.
  final ValueChanged<int>? onChanged;

  @override
  Widget build(BuildContext context) {
    final change = onChanged;
    const constraints = BoxConstraints.tightFor(width: 48, height: 48);
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        IconButton(
          tooltip: 'Giảm số lượng',
          onPressed: change == null || value <= 1
              ? null
              : () => change(value - 1),
          icon: const Icon(Icons.remove),
          constraints: constraints,
        ),
        Tooltip(
          message: 'Nhập số lượng',
          child: InkWell(
            onTap: change == null || max < 1
                ? null
                : () async {
                    final typed = await showDialog<int>(
                      context: context,
                      builder: (_) => _QuantityDialog(value: value, max: max),
                    );
                    if (typed != null && typed != value) change(typed);
                  },
            child: Container(
              constraints: const BoxConstraints(minWidth: 48, minHeight: 48),
              alignment: Alignment.center,
              child: Text('$value'),
            ),
          ),
        ),
        IconButton(
          tooltip: 'Tăng số lượng',
          onPressed: change == null || value >= max
              ? null
              : () => change(value + 1),
          icon: const Icon(Icons.add),
          constraints: constraints,
        ),
      ],
    );
  }
}

class _QuantityDialog extends StatefulWidget {
  const _QuantityDialog({required this.value, required this.max});
  final int value, max;
  @override
  State<_QuantityDialog> createState() => _QuantityDialogState();
}

class _QuantityDialogState extends State<_QuantityDialog> {
  late final _input = TextEditingController(text: '${widget.value}')
    ..selection = TextSelection(
      baseOffset: 0,
      extentOffset: '${widget.value}'.length,
    );
  bool _invalid = false;

  @override
  void dispose() {
    _input.dispose();
    super.dispose();
  }

  void _submit() {
    final quantity = int.tryParse(_input.text);
    if (quantity == null || quantity < 1 || quantity > widget.max) {
      setState(() => _invalid = true);
    } else {
      Navigator.pop(context, quantity);
    }
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: const Text('Nhập số lượng'),
    content: TextField(
      controller: _input,
      autofocus: true,
      keyboardType: TextInputType.number,
      inputFormatters: [
        FilteringTextInputFormatter.digitsOnly,
        LengthLimitingTextInputFormatter(3),
      ],
      decoration: InputDecoration(
        helperText: 'Tối đa ${widget.max}',
        errorText: _invalid ? 'Nhập số từ 1 đến ${widget.max}.' : null,
      ),
      onSubmitted: (_) => _submit(),
    ),
    actions: [
      TextButton(
        onPressed: () => Navigator.pop(context),
        child: const Text('Hủy'),
      ),
      TextButton(onPressed: _submit, child: const Text('Xong')),
    ],
  );
}
